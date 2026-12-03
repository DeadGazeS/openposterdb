package handlers

import (
	"testing"

	"openposterdb/internal/services"
)

// A per-key row that was never saved carries use_kitsu=1, use_mal=1 (column
// defaults) and anime_artwork "id": a save that only touches another field must
// not turn Kitsu/MAL on, and a changed image_source keeps the on/off set.
func TestUpdateKeySettings_LegacyFieldsDoNotEnableKitsuMAL(t *testing.T) {
	db := newHandlersTestDB(t)
	// An old row: only the column defaults (use_kitsu=1, use_mal=1, anime_artwork=id).
	ensureKeyRow(t, db, 1)
	if _, err := db.Exec(`INSERT INTO api_key_settings (api_key_id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	got, err := services.GetAPIKeySettings(db, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !got.UseKitsu || !got.UseMAL {
		t.Fatalf("test premise: column defaults use_kitsu=%v use_mal=%v, want both on", got.UseKitsu, got.UseMAL)
	}
	if o := got.EffectiveArtworkOrder(); o != "t,f,v" {
		t.Errorf("old row: order %q, want t,f,v (anime_artwork=id never used Kitsu/MAL)", o)
	}
	if rec := putKeySettings(t, db, 1, `{"image_source":"f"}`); rec.Code != 200 {
		t.Fatalf("PUT returned %d: %s", rec.Code, rec.Body.String())
	}
	got, _ = services.GetAPIKeySettings(db, 1)
	if o := got.EffectiveArtworkOrder(); o != "f,t,v" {
		t.Errorf("image_source=f on an old row: order %q, want f,t,v", o)
	}
	if rec := putKeySettings(t, db, 1, `{"anime_artwork":"mal"}`); rec.Code != 200 {
		t.Fatalf("PUT returned %d: %s", rec.Code, rec.Body.String())
	}
	got, _ = services.GetAPIKeySettings(db, 1)
	if o := got.EffectiveArtworkOrder(); o != "m,k,f,t,v" {
		t.Errorf("anime_artwork=mal: order %q, want m,k,f,t,v", o)
	}
}

// title_logo_size outside 40-90 is rejected on the per-key route as on the
// global one; an omitted size takes the default.
func TestUpdateKeySettings_TitleLogoSizeRange(t *testing.T) {
	db := newHandlersTestDB(t)
	for _, bad := range []string{`{"title_logo_size":20}`, `{"title_logo_size":200}`, `{"title_logo_size":0}`} {
		if rec := putKeySettings(t, db, 1, bad); rec.Code != 400 {
			t.Errorf("%s: got %d, want 400", bad, rec.Code)
		}
	}
	if rec := putKeySettings(t, db, 1, `{"title_logo_size":55}`); rec.Code != 200 {
		t.Fatalf("size 55: got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := putKeySettings(t, db, 2, `{"lang":"de"}`); rec.Code != 200 {
		t.Fatalf("size omitted on a fresh key: got %d: %s", rec.Code, rec.Body.String())
	}
	if got, _ := services.GetAPIKeySettings(db, 2); got.TitleLogoSize != services.TitleLogoDefaultSize {
		t.Errorf("omitted size stored as %d, want %d", got.TitleLogoSize, services.TitleLogoDefaultSize)
	}
}
