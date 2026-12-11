package services

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// IMDb's episode dataset (title.episode.tsv.gz), opt-in with
// IMDB_EPISODE_DATASET=true (IMDb licenses its datasets for personal and
// non-commercial use only): maps an episode's own IMDb id to its show and
// season/episode number, so an episode id TMDB doesn't know ("tt…" of the
// episode itself) still resolves, through TheTVDB.
//
// ~9 million rows: they are kept in a sorted file on disk (12 bytes a row)
// and looked up there by binary search, not loaded into memory. Refreshed
// every 24 h with an ETag check.

const (
	imdbEpisodesURL       = "https://datasets.imdbws.com/title.episode.tsv.gz"
	imdbEpisodesMaxBytes  = 1 << 30 // decompressed
	imdbEpisodesMagic     = "IMDE"
	imdbEpisodesVersion   = 1
	imdbEpisodesHeaderLen = 16 // magic, version, count, etag length
	imdbEpisodeRowLen     = 12 // id u32, show u32, season u16, episode u16
)

// IMDbEpisode is one row: the show's IMDb id and the episode's numbers.
type IMDbEpisode struct {
	ShowIMDbID string
	Season     uint32
	Episode    uint32
}

// IMDbEpisodes is the dataset file. Lookups before the first load miss.
type IMDbEpisodes struct {
	HTTP *http.Client
	Path string // the sorted file
	URL  string

	mu    sync.RWMutex
	file  *os.File
	count int
	off   int64 // first row
	etag  string
}

var imdbEpisodeDataset atomic.Pointer[IMDbEpisodes]

// SetIMDbEpisodeDataset installs the dataset the resolver consults; nil
// removes it.
func SetIMDbEpisodeDataset(d *IMDbEpisodes) { imdbEpisodeDataset.Store(d) }

func NewIMDbEpisodes(httpClient *http.Client, path string) *IMDbEpisodes {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &IMDbEpisodes{HTTP: httpClient, Path: path, URL: imdbEpisodesURL}
}

// Size is the number of episodes loaded.
func (d *IMDbEpisodes) Size() int {
	if d == nil {
		return 0
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.count
}

// Lookup returns the show and numbers of an episode's IMDb id.
func (d *IMDbEpisodes) Lookup(imdbID string) (IMDbEpisode, bool) {
	if d == nil {
		return IMDbEpisode{}, false
	}
	id, ok := encodeMappingID(imdbID, true)
	if !ok {
		return IMDbEpisode{}, false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.file == nil {
		return IMDbEpisode{}, false
	}
	var row [imdbEpisodeRowLen]byte
	read := func(i int) bool {
		_, err := d.file.ReadAt(row[:], d.off+int64(i)*imdbEpisodeRowLen)
		return err == nil
	}
	lo, hi := 0, d.count
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if !read(mid) {
			return IMDbEpisode{}, false
		}
		if binary.LittleEndian.Uint32(row[:]) < id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= d.count || !read(lo) || binary.LittleEndian.Uint32(row[:]) != id {
		return IMDbEpisode{}, false
	}
	le := binary.LittleEndian
	return IMDbEpisode{
		ShowIMDbID: formatIMDb(le.Uint32(row[4:])),
		Season:     uint32(le.Uint16(row[8:])),
		Episode:    uint32(le.Uint16(row[10:])),
	}, true
}

// Start opens the existing file, then refreshes until ctx is done: every
// 24 h, after a failure in 15 min doubling up to 24 h.
func (d *IMDbEpisodes) Start(ctx context.Context) {
	go func() {
		if err := d.open(); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("IMDb episode file unusable; downloading", "error", err)
		}
		failures := 0
		for {
			wait := imdbRatingsRefresh
			if err := d.Refresh(ctx); err != nil {
				failures++
				wait = min(imdbRatingsRetry<<(failures-1), imdbRatingsRefresh)
				slog.Warn("IMDb episode dataset refresh failed", "error", err, "retry_in", wait)
			} else {
				failures = 0
			}
			if sleepCtx(ctx, wait) != nil {
				return
			}
		}
	}()
}

// Refresh downloads the dataset unless the loaded copy's ETag still matches,
// writes the sorted file and swaps it in.
func (d *IMDbEpisodes) Refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent())
	d.mu.RLock()
	etag := d.etag
	d.mu.RUnlock()
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	defer gz.Close()
	rows, err := parseIMDbEpisodes(io.LimitReader(gz, imdbEpisodesMaxBytes))
	if err != nil {
		return err
	}
	tmp, err := writeIMDbEpisodes(d.Path, rows, resp.Header.Get("ETag"))
	if err != nil {
		return err
	}
	if err := d.replace(tmp); err != nil {
		return err
	}
	slog.Info("IMDb episode dataset loaded", "episodes", len(rows)/imdbEpisodeRowLen)
	return nil
}

// parseIMDbEpisodes reads title.episode.tsv (tconst, parentTconst,
// seasonNumber, episodeNumber; header first) into sorted 12-byte rows. Rows
// without numbers, or with numbers beyond 65535, are left out.
func parseIMDbEpisodes(rd io.Reader) ([]byte, error) {
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	// Room for 16 M episodes (IMDb lists about 9 M): growing past the
	// capacity copies the rows, and memory never touched isn't used.
	rows := make([]byte, 0, 16_000_000*imdbEpisodeRowLen)
	var row [imdbEpisodeRowLen]byte
	le := binary.LittleEndian
	sorted, last := true, uint32(0)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 4 || f[0] == "tconst" {
			continue
		}
		id, ok1 := encodeMappingID(f[0], true)
		show, ok2 := encodeMappingID(f[1], true)
		season, err1 := strconv.ParseUint(f[2], 10, 16)
		episode, err2 := strconv.ParseUint(f[3], 10, 16)
		if !ok1 || !ok2 || err1 != nil || err2 != nil {
			continue
		}
		if id < last {
			sorted = false
		}
		last = id
		le.PutUint32(row[0:], id)
		le.PutUint32(row[4:], show)
		le.PutUint16(row[8:], uint16(season))
		le.PutUint16(row[10:], uint16(episode))
		rows = append(rows, row[:]...)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("IMDb episode dataset has no usable rows")
	}
	if !sorted {
		// In place: a sorted copy would double the memory.
		sort.Sort(imdbEpisodeRows(rows))
	}
	return rows, nil
}

// imdbEpisodeRows sorts 12-byte rows by episode id, in place.
type imdbEpisodeRows []byte

func (r imdbEpisodeRows) Len() int { return len(r) / imdbEpisodeRowLen }
func (r imdbEpisodeRows) Less(i, j int) bool {
	return binary.LittleEndian.Uint32(r[i*imdbEpisodeRowLen:]) < binary.LittleEndian.Uint32(r[j*imdbEpisodeRowLen:])
}
func (r imdbEpisodeRows) Swap(i, j int) {
	var tmp [imdbEpisodeRowLen]byte
	a, b := r[i*imdbEpisodeRowLen:(i+1)*imdbEpisodeRowLen], r[j*imdbEpisodeRowLen:(j+1)*imdbEpisodeRowLen]
	copy(tmp[:], a)
	copy(a, b)
	copy(b, tmp[:])
}

// writeIMDbEpisodes writes the sorted file next to path and returns the
// written file's name; replace swaps it in.
func writeIMDbEpisodes(path string, rows []byte, etag string) (string, error) {
	if path == "" {
		return "", errors.New("no IMDb episode file path")
	}
	hdr := make([]byte, imdbEpisodesHeaderLen, imdbEpisodesHeaderLen+len(etag))
	copy(hdr, imdbEpisodesMagic)
	le := binary.LittleEndian
	le.PutUint32(hdr[4:], imdbEpisodesVersion)
	le.PutUint32(hdr[8:], uint32(len(rows)/imdbEpisodeRowLen))
	le.PutUint32(hdr[12:], uint32(len(etag)))
	hdr = append(hdr, etag...)
	// Written in two parts: one buffer of header and rows would copy the
	// ~100 MB of rows once more.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return "", err
	}
	_, err1 := tmp.Write(hdr)
	_, err2 := tmp.Write(rows)
	err3 := tmp.Close()
	if err := errors.Join(err1, err2, err3); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// openIMDbEpisodesFile opens a sorted file and checks its header and size.
func openIMDbEpisodesFile(path string) (f *os.File, count int, off int64, etag string, err error) {
	f, err = os.Open(path)
	if err != nil {
		return nil, 0, 0, "", err
	}
	bad := errors.New("not an IMDb episode file of this version")
	var hdr [imdbEpisodesHeaderLen]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil || string(hdr[:4]) != imdbEpisodesMagic {
		f.Close()
		return nil, 0, 0, "", bad
	}
	le := binary.LittleEndian
	count, etagLen := int(le.Uint32(hdr[8:])), int(le.Uint32(hdr[12:]))
	st, err := f.Stat()
	if err != nil || le.Uint32(hdr[4:]) != imdbEpisodesVersion || st.Size() != int64(imdbEpisodesHeaderLen+etagLen+count*imdbEpisodeRowLen) {
		f.Close()
		return nil, 0, 0, "", bad
	}
	tag := make([]byte, etagLen)
	if _, err := f.ReadAt(tag, imdbEpisodesHeaderLen); err != nil {
		f.Close()
		return nil, 0, 0, "", bad
	}
	return f, count, int64(imdbEpisodesHeaderLen + etagLen), string(tag), nil
}

// open opens the sorted file at startup.
func (d *IMDbEpisodes) open() error {
	if d.Path == "" {
		return os.ErrNotExist
	}
	f, count, off, etag, err := openIMDbEpisodesFile(d.Path)
	if err != nil {
		return err
	}
	d.mu.Lock()
	old := d.file
	d.file, d.count, d.off, d.etag = f, count, off, etag
	d.mu.Unlock()
	if old != nil {
		old.Close()
	}
	return nil
}

// replace swaps a newly written file in for the open one. The open file is
// closed first, since Windows refuses to replace an open file; lookups wait
// for the lock meanwhile. A failed rename keeps the old file.
func (d *IMDbEpisodes) replace(tmp string) error {
	check, _, _, _, err := openIMDbEpisodesFile(tmp)
	if err != nil {
		os.Remove(tmp)
		return err
	}
	check.Close()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file != nil {
		d.file.Close()
		d.file, d.count = nil, 0
	}
	renameErr := os.Rename(tmp, d.Path)
	if renameErr != nil {
		os.Remove(tmp)
	}
	f, count, off, etag, err := openIMDbEpisodesFile(d.Path)
	if err != nil {
		return errors.Join(renameErr, err)
	}
	d.file, d.count, d.off, d.etag = f, count, off, etag
	return renameErr
}

// imdbEpisodeID turns a bare episode IMDb id the dataset knows into the
// episode id form ("episode-<show>-S<s>E<e>"); ok false when it doesn't.
func imdbEpisodeID(imdbID string) (string, bool) {
	e, ok := imdbEpisodeDataset.Load().Lookup(imdbID)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("episode-%s-S%dE%d", e.ShowIMDbID, e.Season, e.Episode), true
}
