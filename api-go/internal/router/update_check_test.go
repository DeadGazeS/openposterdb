package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateCheckRoute(t *testing.T) {
	r := authTestRouter(t, 0)

	// Needs an admin session like the rest of /api/admin.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/admin/update-check", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: got %d want 401", rec.Code)
	}

	token := adminToken(t, r)
	call := func(method string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/admin/update-check", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// A test binary reports Version "dev": not a testing build, so no network
	// and "nothing available".
	rec = call(http.MethodGet)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET: got %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Available bool `json:"available"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Available {
		t.Fatalf("body %q: %+v %v", rec.Body.String(), got, err)
	}

	if rec := call(http.MethodPost); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: got %d want 405", rec.Code)
	}
}
