package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type stubTransport func(*http.Request) (*http.Response, error)

func (f stubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func statusClient(code int) *http.Client {
	return &http.Client{Transport: stubTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
}

func TestCheckServiceKeyStatuses(t *testing.T) {
	cases := []struct {
		name string
		code int
		want KeyStatus
	}{
		{"ok", 200, KeyValid},
		{"unauthorized", 401, KeyInvalid},
		{"forbidden", 403, KeyInvalid},
		{"rate limited", 429, KeyLimited},
		{"provider down", 503, KeyUnverified},
	}
	for _, svc := range []string{"tmdb", "omdb", "mdblist", "fanart", "trakt", "tvdb"} {
		for _, c := range cases {
			got := CheckServiceKeyCtx(context.Background(), svc, "abcdef123456", statusClient(c.code))
			if got.Status != c.want {
				t.Errorf("%s/%s: status = %q, want %q", svc, c.name, got.Status, c.want)
			}
			if (c.want == KeyInvalid || c.want == KeyUnverified) && got.Detail == "" {
				t.Errorf("%s/%s: no detail", svc, c.name)
			}
		}
	}
}

func TestCheckServiceKeyTransportErrorIsUnverified(t *testing.T) {
	client := &http.Client{Transport: stubTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: boom")
	})}
	got := CheckServiceKeyCtx(context.Background(), "tmdb", "abcdef123456", client)
	if got.Status != KeyUnverified {
		t.Fatalf("status = %q, want unverified", got.Status)
	}
}

func TestCheckServiceKeyMalformedNeverCallsProvider(t *testing.T) {
	client := &http.Client{Transport: stubTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("provider called for a malformed key")
		return nil, nil
	})}
	for _, k := range []string{"", "abc", "has space123", "bad&key=1234"} {
		if got := CheckServiceKeyCtx(context.Background(), "tmdb", k, client); got.Status != KeyInvalid {
			t.Errorf("key %q: status = %q, want invalid", k, got.Status)
		}
	}
}

// The save-time validation stays tolerant: only a definitive rejection fails.
func TestValidateServiceKeyStillToleratesUnverified(t *testing.T) {
	for _, code := range []int{200, 429, 503} {
		if err := ValidateServiceKeyCtx(context.Background(), "tmdb", "abcdef123456", statusClient(code)); err != nil {
			t.Errorf("HTTP %d rejected a key: %v", code, err)
		}
	}
	if err := ValidateServiceKeyCtx(context.Background(), "tmdb", "abcdef123456", statusClient(401)); err == nil {
		t.Error("401 should reject")
	}
}

func TestCheckStoredKeys(t *testing.T) {
	m := NewServiceKeyManager(nil, []byte("secret"), nil, &http.Client{}, "tmdb-key-123456", []string{"mdb-key-111111", "mdb-key-222222"}, "", "", "", "")

	res, ok := m.CheckStoredKeys(context.Background(), "mdblist", statusClient(200))
	if !ok || len(res) != 2 {
		t.Fatalf("ok=%v results=%d, want 2", ok, len(res))
	}
	for _, r := range res {
		if r.Status != KeyValid || r.ID == "" || r.Masked == "" {
			t.Errorf("bad result %+v", r)
		}
		if strings.Contains(r.Masked, "mdb-key-111111") || strings.Contains(r.Masked, "mdb-key-222222") {
			t.Errorf("masked form leaks the key: %q", r.Masked)
		}
	}

	if res, ok := m.CheckStoredKeys(context.Background(), "tmdb", statusClient(401)); !ok || len(res) != 1 || res[0].Status != KeyInvalid {
		t.Errorf("env-set tmdb key: ok=%v res=%+v", ok, res)
	}
	if res, ok := m.CheckStoredKeys(context.Background(), "omdb", statusClient(200)); !ok || len(res) != 0 {
		t.Errorf("service with no keys: ok=%v res=%+v", ok, res)
	}
	if _, ok := m.CheckStoredKeys(context.Background(), "nope", statusClient(200)); ok {
		t.Error("unknown service reported ok")
	}
}

func bodyClient(code int, body string) *http.Client {
	return &http.Client{Transport: stubTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

// OMDb answers 401 both for a wrong key and for a valid key over its daily
// quota; only the first is an invalid key.
func TestCheckServiceKeyOMDbQuotaIsNotInvalid(t *testing.T) {
	got := CheckServiceKeyCtx(context.Background(), "omdb", "abcdef12", bodyClient(401, `{"Response":"False","Error":"Request limit reached!"}`))
	if got.Status != KeyLimited {
		t.Errorf("quota: %+v", got)
	}
	got = CheckServiceKeyCtx(context.Background(), "omdb", "abcdef12", bodyClient(401, `{"Response":"False","Error":"Invalid API key!"}`))
	if got.Status != KeyInvalid || !strings.Contains(got.Detail, "Invalid API key!") {
		t.Errorf("wrong key: %+v", got)
	}
}
