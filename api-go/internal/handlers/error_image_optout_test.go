package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "openposterdb/internal/errors"
	"openposterdb/internal/services"
)

// ?errorImage=0 (or false) opts out of the error image: a failure answers its
// real status as JSON, so a client probing with HEAD sees a 404 for missing
// artwork. Without it (or with any other value) the error image stays.
func TestParseImageQuery_ErrorImageOptOut(t *testing.T) {
	for raw, want := range map[string]bool{"0": true, "false": true, "1": false, "true": false, "": false} {
		q := parseImageQuery(httptest.NewRequest(http.MethodGet, "/x?errorImage="+raw, nil))
		if q.NoErrorImage != want {
			t.Errorf("errorImage=%q: NoErrorImage %v, want %v", raw, q.NoErrorImage, want)
		}
	}
}

func TestWriteServeError_OptOutAnswersRealStatus(t *testing.T) {
	optOut := &ImageQuery{NoErrorImage: true}
	for _, c := range []struct {
		err  error
		want int
	}{
		{apperr.NewIDNotFound("no poster artwork available for this title"), 404},
		{apperr.NewAPIError(context.DeadlineExceeded), 504},
		{apperr.NewNotConfigured("TMDB API key not configured"), 503},
		{&apperr.AppError{Status: 422, Message: "no artwork source is on"}, 422},
	} {
		rec := httptest.NewRecorder()
		writeServeError(rec, "poster", optOut, c.err)
		if rec.Code != c.want || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%v: got %d %q, want %d JSON", c.err, rec.Code, rec.Header().Get("Content-Type"), c.want)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%v: Cache-Control %q, want no-store", c.err, rec.Header().Get("Cache-Control"))
		}
	}
}

// End to end: a HEAD probe with the opt-out gets the failure's status.
func TestHandleImage_ErrorImageOptOut(t *testing.T) {
	db := newHandlersTestDB(t)
	raw, hash, prefix := services.GenerateAPIKey()
	if _, err := services.CreateAPIKey(db, "test", hash, prefix, "", 1); err != nil {
		t.Fatal(err)
	}
	deps := ImageDeps{DB: db, Config: &ImageServeConfig{}} // no TMDB client: 503
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return false, nil }))
	for path, want := range map[string]int{
		"/" + raw + "/imdb/poster-default/tt0111161.jpg?errorImage=0": 503,
		"/" + raw + "/imdb/poster-default/tt0111161.jpg":              200,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, path, nil))
		if rec.Code != want {
			t.Errorf("HEAD %s: %d, want %d", path, rec.Code, want)
		}
	}
}
