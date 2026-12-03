package handlers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"openposterdb/internal/services"
)

// A failed settings read is our failure: an error image (no-store), not a
// render with default settings served with a one-hour max-age.
func TestHandleImage_SettingsReadError_500(t *testing.T) {
	// Free key: the globals read fails.
	db := newHandlersTestDB(t)
	db.Close()
	deps := ImageDeps{DB: db, Config: &ImageServeConfig{}}
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return true, nil }))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+freeAPIKey+"/imdb/poster-default/tt0111161.jpg", nil))
	assertErrorImage(t, rec, "free key")
	if strings.Contains(rec.Header().Get("Cache-Control"), "max-age") {
		t.Errorf("free key: cacheable answer %q", rec.Header().Get("Cache-Control"))
	}

	// Per-key: the key is found, its settings read fails.
	db = newHandlersTestDB(t)
	db.SetMaxOpenConns(1)
	raw, hash, prefix := services.GenerateAPIKey()
	if _, err := services.CreateAPIKeyCtx(context.Background(), db, "k", hash, prefix, "", 1); err != nil {
		t.Fatal(err)
	}
	deps = ImageDeps{DB: db, Config: &ImageServeConfig{}}
	mux = http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return false, nil }))
	path := "/" + raw + "/imdb/poster-default/tt0111161.jpg"

	// No stored settings is not an error: on to the TMDB check (error image here).
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	assertErrorImage(t, rec, "no stored settings (TMDB not configured)")

	if _, err := db.Exec(`ALTER TABLE api_key_settings RENAME TO aks_gone`); err != nil {
		t.Fatal(err)
	}
	if err := services.SetGlobalSettingCtx(context.Background(), db, "lang", "en"); err != nil { // bump the cache
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	assertErrorImage(t, rec, "per-key read failed")
}

// A disabled free key is a 403 with the same message on isValid as on the
// image routes.
func TestHandleIsValid_FreeKeyDisabled_403(t *testing.T) {
	db := newHandlersTestDB(t)
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/isValid", HandleIsValid(db, func() (bool, error) { return false, nil }, nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+freeAPIKey+"/isValid", nil))
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "free api key is disabled") {
		t.Errorf("got %d %s, want 403 free api key is disabled", rec.Code, rec.Body.String())
	}
}

// The global settings PUT rejects unknown enum values like the per-key route
// instead of storing them and normalising on read.
func TestHandleUpdateSettings_RejectsUnknownEnums(t *testing.T) {
	db := newHandlersTestDB(t)
	put := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		HandleUpdateSettings(db, false, true, true)(rec, req)
		return rec
	}
	for _, field := range []string{
		"image_source", "poster_fit", "anime_artwork",
		"poster_badge_style", "episode_badge_style", "logo_label_style",
		"backdrop_badge_shape", "poster_badge_direction", "episode_badge_direction",
	} {
		rec := put(`{"` + field + `":"bogus"}`)
		want := `invalid ` + field + ` \"bogus\": must be one of`
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: got %d %s, want 400 %s", field, rec.Code, rec.Body.String(), want)
		}
	}
	globals, err := services.GetGlobalSettingsCtx(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if v := globals["poster_fit"]; v == "bogus" {
		t.Error("a rejected value was stored")
	}
	// Valid values (aliases included) still pass.
	if rec := put(`{"image_source":"f","poster_fit":"blur","anime_artwork":"kitsu","poster_badge_style":"h","logo_label_style":"o","backdrop_badge_shape":"p","poster_badge_direction":"v"}`); rec.Code != 200 {
		t.Errorf("valid values: got %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// A failed read of the free-key flag is our failure too: an error image with
// X-Error-Status 500, not JSON.
func TestHandleImage_FreeKeyFlagReadError(t *testing.T) {
	deps := ImageDeps{DB: newHandlersTestDB(t), Config: &ImageServeConfig{}}
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return false, errors.New("db gone") }))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+freeAPIKey+"/imdb/poster-default/tt0111161.jpg", nil))
	assertErrorImage(t, rec, "free key flag read failed")
	if got := rec.Header().Get("X-Error-Status"); got != "500" {
		t.Errorf("X-Error-Status %q, want 500", got)
	}
}
