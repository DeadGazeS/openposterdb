package image

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"openposterdb/internal/services"
)

// kitsuDownStub: Kitsu answers 503; TMDB knows the anime's IMDb id.
type kitsuDownStub struct{}

func (kitsuDownStub) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case strings.Contains(req.URL.Host, "kitsu"):
		return &http.Response{StatusCode: 503, Header: http.Header{}, Body: nopCloser{bytes.NewReader(nil)}}, nil
	case strings.HasSuffix(req.URL.Path, "/find/tt1355642"):
		return jsonResponse(`{"tv_results":[{"id":31911,"name":"FMA","poster_path":"/p.jpg","popularity":5}]}`), nil
	case strings.HasSuffix(req.URL.Path, "/tv/31911"):
		return jsonResponse(`{"external_ids":{"imdb_id":"tt1355642"}}`), nil
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: nopCloser{bytes.NewReader([]byte("{}"))}}, nil
}

// Kitsu down: a kitsu: id is served through the anime list's IMDb
// equivalent, marked Degraded, instead of an error image.
func TestResolveKitsuMal_DownUsesAnimeList(t *testing.T) {
	saved := services.KitsuRetry
	services.KitsuRetry.BaseDelay, services.KitsuRetry.MaxDelay = time.Millisecond, time.Millisecond
	t.Cleanup(func() { services.KitsuRetry = saved })

	m := services.NewIDMappings(nil, "")
	if err := m.LoadAnimeList([]byte(`[{"mal_id":5114,"kitsu_id":3936,"imdb_id":"tt1355642","themoviedb_id":{"tv":31911},"type":"TV"}]`)); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: kitsuDownStub{}}
	clients := services.IDClients{TMDB: services.NewTmdbClient("k", client), Kitsu: services.NewKitsuClient(client), Mappings: m}
	r, err := resolveKitsuMalDirect(context.Background(), nil, services.IDTypeKitsu, "3936", clients)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Degraded || r.TMDbID != 31911 {
		t.Fatalf("got %+v", r)
	}
	// Not in the list: the outage is the answer.
	if _, err := resolveKitsuMalDirect(context.Background(), nil, services.IDTypeKitsu, "1", clients); err == nil || services.IsIDNotFound(err) {
		t.Fatalf("unknown id: err = %v, want the outage", err)
	}
}
