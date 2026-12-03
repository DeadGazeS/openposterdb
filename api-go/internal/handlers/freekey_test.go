package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The try-it-out card locks Fanart.tv / TheTVDB without a key, so the free-key
// defaults say whether they are configured.
func TestHandleFreeKeySettings_KeyAvailability(t *testing.T) {
	db := newHandlersTestDB(t)
	yes, no := func() bool { return true }, func() bool { return false }
	rec := httptest.NewRecorder()
	HandleFreeKeySettings(db, yes, no, yes)(rec, httptest.NewRequest(http.MethodGet, "/api/free-key/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["fanart_available"] != false || body["tvdb_available"] != true {
		t.Errorf("fanart_available=%v tvdb_available=%v, want false/true", body["fanart_available"], body["tvdb_available"])
	}
	if body["artwork_order"] != "t,f,v" {
		t.Errorf("artwork_order = %v, want the default t,f,v", body["artwork_order"])
	}

	rec = httptest.NewRecorder()
	HandleFreeKeySettings(db, no, yes, yes)(rec, httptest.NewRequest(http.MethodGet, "/api/free-key/settings", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("free key off: status %d, want 401", rec.Code)
	}
}
