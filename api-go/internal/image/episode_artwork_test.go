package image

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"openposterdb/internal/services"
)

// episodeStub serves TMDB images, TheTVDB (login, an episode record) and
// Kitsu (an episode list) with their image files.
type episodeStub struct {
	tvdbImage  string // the episode record's image field
	kitsuThumb string
	tvdbCalls  int
}

func (s *episodeStub) RoundTrip(req *http.Request) (*http.Response, error) {
	host, path := req.URL.Host, req.URL.Path
	body := func(b string) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte(b))}}, nil
	}
	switch {
	case strings.Contains(host, "image.tmdb.org"):
		return body("tmdb:" + path)
	case host == "tvdb.test" && path == "/login":
		return jsonResponse(`{"data":{"token":"t"}}`), nil
	case host == "tvdb.test" && strings.HasPrefix(path, "/episodes/"):
		s.tvdbCalls++
		return jsonResponse(`{"data":{"id":900,"seriesId":77,"aired":"2020-01-01","number":1,"seasonNumber":1,"image":"` + s.tvdbImage + `"}}`), nil
	case host == "artworks.thetvdb.com":
		return body("tvdb:" + path)
	case strings.Contains(host, "kitsu.io"):
		return jsonResponse(`{"data":[{"attributes":{"number":3,"thumbnail":{"original":"` + s.kitsuThumb + `"}}}]}`), nil
	case strings.Contains(host, "media.kitsu"):
		return body("kitsu:" + path)
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("{}"))}}, nil
}

func episodeParams(t *testing.T, stub *episodeStub, order string) ServeParams {
	t.Helper()
	client := &http.Client{Transport: stub}
	s := services.DefaultRenderSettings()
	s.ArtworkOrder = order
	tvdb := services.NewTVDBClient("k", client)
	tvdb.BaseURL = "https://tvdb.test"
	return ServeParams{
		Context:  context.Background(),
		TMDB:     services.NewTmdbClient("k", client),
		TVDB:     tvdb,
		Kitsu:    services.NewKitsuClient(client),
		Kind:     "episode",
		Settings: &s,
		CacheDir: t.TempDir(),
	}
}

func tmdbEpisode() *services.ResolvedID {
	still := "/still.jpg"
	return &services.ResolvedID{TMDbID: 1, MediaType: services.MediaTypeEpisode, Episode: &services.EpisodeInfo{
		ShowTMDbID: 1, SeasonNumber: 1, EpisodeNumber: 1, StillPath: &still, InTMDB: true, TVDBEpisodeID: 900, ShowTVDBID: 77,
	}}
}

// Episodes follow the artwork order: TheTVDB above TMDB gives TheTVDB's
// episode image (matched through TMDB's link to it), TMDB first its still.
func TestEpisodeArtwork_FollowsOrder(t *testing.T) {
	stub := &episodeStub{tvdbImage: "/banners/episodes/77/900.jpg"}
	r, err := episodeParams(t, stub, "v,t").fetchBaseArtworkEx(tmdbEpisode(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "tvdb:/banners/episodes/77/900.jpg" || r.Source != services.ArtworkTVDB {
		t.Fatalf("v,t: got %q source=%q err=%v, want TheTVDB's image", r.Bytes, r.Source, err)
	}
	r, err = episodeParams(t, &episodeStub{tvdbImage: "x"}, "t,v").fetchBaseArtworkEx(tmdbEpisode(), services.ImageSizeMedium)
	if err != nil || string(r.Bytes) != "tmdb:/t/p/w780/still.jpg" || r.Source != services.ArtworkTMDB {
		t.Fatalf("t,v: got %q source=%q err=%v, want the TMDB still", r.Bytes, r.Source, err)
	}
}

// Fanart.tv has no episode images: an order of Fanart then TMDB gives the
// TMDB still; Fanart alone has nothing (404).
func TestEpisodeArtwork_FanartSkipped(t *testing.T) {
	p := episodeParams(t, &episodeStub{}, "f,t")
	if r, err := p.fetchBaseArtworkEx(tmdbEpisode(), services.ImageSizeMedium); err != nil || r.Source != services.ArtworkTMDB {
		t.Fatalf("f,t: got source=%q err=%v, want TMDB", r.Source, err)
	}
	p = episodeParams(t, &episodeStub{}, "f")
	if _, err := p.fetchBaseArtworkEx(tmdbEpisode(), services.ImageSizeMedium); !services.IsIDNotFound(err) {
		t.Fatalf("f: err=%v, want not found", err)
	}
}

// An episode only TheTVDB has carries its image from the resolver; no TMDB
// still, so TheTVDB answers even below TMDB.
func TestEpisodeArtwork_TVDBOnlyEpisode(t *testing.T) {
	stub := &episodeStub{}
	r := &services.ResolvedID{MediaType: services.MediaTypeEpisode, Episode: &services.EpisodeInfo{
		ShowTMDbID: 10918, SeasonNumber: 38, EpisodeNumber: 1, ShowTVDBID: 77, TVDBEpisodeID: 901, TVDBSeason: 38, TVDBEpisode: 1,
		TVDBImage: "https://artworks.thetvdb.com/banners/v4/episode/901.jpg",
	}}
	res, err := episodeParams(t, stub, "t,f,v").fetchBaseArtworkEx(r, services.ImageSizeMedium)
	if err != nil || string(res.Bytes) != "tvdb:/banners/v4/episode/901.jpg" {
		t.Fatalf("got %q err=%v, want TheTVDB's image", res.Bytes, err)
	}
	if stub.tvdbCalls != 0 {
		t.Errorf("tvdb API calls = %d, want 0 (the image came with the resolve)", stub.tvdbCalls)
	}
}

// Every source off: 422, as for other kinds.
func TestEpisodeArtwork_NoSource(t *testing.T) {
	p := episodeParams(t, &episodeStub{}, "none")
	if _, err := p.fetchBaseArtworkEx(tmdbEpisode(), services.ImageSizeMedium); err == nil || !strings.Contains(err.Error(), "no artwork source") {
		t.Fatalf("err=%v, want no artwork source", err)
	}
}

// Episodes only TheTVDB has get a tvdb: title key of their own; before, all
// of them shared "tmdb:episode-0-S…".
func TestWithTitleIdentity_TVDBOnlyEpisode(t *testing.T) {
	p := ServeParams{}
	key := func(s, e uint32) string {
		r := &services.ResolvedID{MediaType: services.MediaTypeEpisode, Episode: &services.EpisodeInfo{
			ShowTVDBID: 77, TVDBSeason: s, TVDBEpisode: e, SeasonNumber: s, EpisodeNumber: e,
		}}
		return p.withTitleIdentity(r).TitleKey
	}
	if a, b := key(38, 1), key(38, 2); a != "tvdb:episode-77-S38E1" || a == b {
		t.Errorf("keys %q %q", a, b)
	}
	r := tmdbEpisode()
	if k := p.withTitleIdentity(r).TitleKey; k != "tmdb:episode-1-S1E1" {
		t.Errorf("TMDB episode key %q", k)
	}
}

// Anime: Kitsu's episode thumbnail, found through the anime list's season
// and offset (TheTVDB S1E15 = the second entry's episode 3).
func TestEpisodeArtwork_KitsuThumbnail(t *testing.T) {
	m := services.NewIDMappings(nil, "")
	if err := m.LoadAnimeList([]byte(`[
	 {"kitsu_id":1,"tvdb_id":500,"type":"TV","season":{"tvdb":1}},
	 {"kitsu_id":2,"tvdb_id":500,"type":"TV","season":{"tvdb":1},"episode_offset":{"tvdb":12}}]`)); err != nil {
		t.Fatal(err)
	}
	stub := &episodeStub{kitsuThumb: "https://media.kitsu.app/episodes/thumbnails/3/original.jpg"}
	p := episodeParams(t, stub, "k,t")
	p.Mappings = m
	r := &services.ResolvedID{MediaType: services.MediaTypeEpisode, Episode: &services.EpisodeInfo{ShowTVDBID: 500, TVDBSeason: 1, TVDBEpisode: 15}}
	res, err := p.fetchBaseArtworkEx(r, services.ImageSizeMedium)
	if err != nil || string(res.Bytes) != "kitsu:/episodes/thumbnails/3/original.jpg" || res.Source != services.ArtworkKitsu {
		t.Fatalf("got %q source=%q err=%v, want Kitsu's thumbnail", res.Bytes, res.Source, err)
	}
	// Not an anime the list knows: Kitsu is skipped.
	r.Episode.ShowTVDBID = 999
	if _, err := p.fetchBaseArtworkEx(r, services.ImageSizeMedium); !services.IsIDNotFound(err) {
		t.Fatalf("non-anime: err=%v, want not found", err)
	}
}
