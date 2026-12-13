package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func newLandscapePreviewHandler(t *testing.T) *PreviewHandler {
	t.Helper()
	return NewPreviewHandler(context.Background(), newHandlersTestDB(t), &PreviewConfig{CacheDir: t.TempDir(), ImageQuality: 80})
}

const twoBadgeLayout = `{"top":{"per_row":2,"rows":1,"start":"r"},"order":["imdb","tmdb","rt","mc","trakt"]}`

func TestPreview_Landscape(t *testing.T) {
	h := newLandscapePreviewHandler(t)
	q := url.Values{"layout": {twoBadgeLayout}}
	req := httptest.NewRequest(http.MethodGet, "/api/key/me/preview/landscape?"+q.Encode(), nil)
	rec := httptest.NewRecorder()
	h.HandleLandscape(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Body.Len() == 0 {
		t.Fatalf("got %d %q len=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
}

// The badge count follows the landscape layout of the request, and the
// landscape default layout when none is sent; both match the backdrop's
// derivation without sharing state with it.
func TestPreview_LandscapeBadgeCountFollowsLayout(t *testing.T) {
	h := newLandscapePreviewHandler(t)
	build := func(kind, rawQuery string) *previewBuild {
		req := httptest.NewRequest(http.MethodGet, "/x?"+rawQuery, nil)
		b, ok := h.previewBuild(httptest.NewRecorder(), req, kind)
		if !ok {
			t.Fatalf("previewBuild(%s) failed", kind)
		}
		return b
	}
	q := url.Values{"layout": {twoBadgeLayout}}.Encode()
	if b := build("landscape", q); len(b.badges) != 2 || b.layout.Total() != 2 {
		t.Fatalf("landscape with 2-badge layout: %d badges, layout total %d", len(b.badges), b.layout.Total())
	}
	if b := build("landscape", ""); len(b.badges) != 5 {
		t.Fatalf("landscape default: want 5 badges, got %d", len(b.badges))
	}
	// Same size/scale derivation as the backdrop.
	l, bd := build("landscape", ""), build("backdrop", "")
	if l.targetWidth != bd.targetWidth || l.badgeScale != bd.badgeScale || l.targetWidth == 0 {
		t.Fatalf("landscape width/scale %d/%v vs backdrop %d/%v", l.targetWidth, l.badgeScale, bd.targetWidth, bd.badgeScale)
	}
}

func TestSampleArtwork_Landscape(t *testing.T) {
	if len(sampleArtwork("landscape")) == 0 {
		t.Fatal("no sample artwork for landscape")
	}
}
