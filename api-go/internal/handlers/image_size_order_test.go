package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	stderrors "errors"

	apperr "openposterdb/internal/errors"
)

// A bad ?imageSize= is a 400 even when the settings read fails: the request
// is checked before the server's state.
func TestHandleImage_BadImageSizeBeforeSettingsRead(t *testing.T) {
	db := newHandlersTestDB(t)
	db.Close() // every read fails
	deps := ImageDeps{DB: db, Config: &ImageServeConfig{}}
	mux := http.NewServeMux()
	mux.Handle("/{apiKey}/{rest...}", HandleImage(func() ImageDeps { return deps }, func() (bool, error) { return true, nil }))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+freeAPIKey+"/imdb/poster-default/tt0111161.jpg?imageSize=huge", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

// The caller's own mistakes stay JSON even when they reach writeServeError.
func TestWriteServeError_ClientErrorsStayJSON(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		writeServeError(rec, "poster", nil, &apperr.AppError{Status: status, Message: "x"})
		if rec.Code != status || rec.Header().Get("X-Error-Reason") != "" {
			t.Errorf("%d: got %d, X-Error-Reason %q; want a JSON %d", status, rec.Code, rec.Header().Get("X-Error-Reason"), status)
		}
	}
	rec := httptest.NewRecorder()
	writeServeError(rec, "poster", nil, stderrors.New("boom"))
	if rec.Code != http.StatusOK || rec.Header().Get("X-Error-Reason") == "" {
		t.Errorf("own failure: got %d, want the error image", rec.Code)
	}
}
