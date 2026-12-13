package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// ?key= answers the rows of one requested id (the fetch dialogue), of the
// route's kind only; a failing lookup is a 500.
func TestHandleListImages_KeyLookup(t *testing.T) {
	db := newHandlersTestDB(t)
	for _, r := range []struct{ key, kind string }{
		{"imdb/tt1", "p"}, {"imdb/tt1_t_en@x", "p"}, {"imdb/tt12", "p"}, {"imdb/tt1_f", "b"},
	} {
		if _, err := db.Exec(`INSERT INTO image_meta (cache_key, image_type, created_at, updated_at) VALUES (?, ?, 0, 0)`, r.key, r.kind); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	HandleListImages(db, "p")(rec, httptest.NewRequest(http.MethodGet, "/api/admin/posters?key=imdb/tt1", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Items []struct {
			CacheKey string `json:"cache_key"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Total != 2 || len(resp.Items) != 2 {
		t.Errorf("got %+v, want the two imdb/tt1 posters", resp)
	}

	db.Close()
	rec = httptest.NewRecorder()
	HandleListImages(db, "p")(rec, httptest.NewRequest(http.MethodGet, "/api/admin/posters?key=imdb/tt1", nil))
	if rec.Code != 500 {
		t.Errorf("closed DB: status %d, want 500", rec.Code)
	}
}
