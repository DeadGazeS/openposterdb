package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQueryFromBody(t *testing.T) {
	var gotMethod, gotQuery string
	h := QueryFromBody(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotQuery = r.Method, r.URL.RawQuery
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x",
		strings.NewReader(`{"ratings_limit":5,"ratings_exclude":"","blur":true,"colors":"{\"a\":1}"}`)))
	if rec.Code != 200 || gotMethod != http.MethodGet {
		t.Fatalf("code %d method %s", rec.Code, gotMethod)
	}
	for _, want := range []string{"ratings_limit=5", "ratings_exclude=", "blur=true", "colors=%7B%22a%22%3A1%7D"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q missing %q", gotQuery, want)
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":[1]}`)))
	if rec.Code != 400 {
		t.Errorf("nested value: got %d want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`nope`)))
	if rec.Code != 400 {
		t.Errorf("bad json: got %d want 400", rec.Code)
	}

	gotQuery = ""
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x?a=1", nil))
	if gotQuery != "a=1" {
		t.Errorf("GET must pass through, got %q", gotQuery)
	}
}
