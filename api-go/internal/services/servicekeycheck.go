package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	apperr "openposterdb/internal/errors"
)

// KeyStatus is the outcome of a live provider check of one key.
type KeyStatus string

const (
	// KeyValid: the provider accepted the key.
	KeyValid KeyStatus = "valid"
	// KeyInvalid: the provider (or the key's shape) rejected it.
	KeyInvalid KeyStatus = "invalid"
	// KeyLimited: the provider refused for quota or rate limit, so it said
	// nothing about the key itself (a valid key can be in this state).
	KeyLimited KeyStatus = "limited"
	// KeyUnverified: no answer either way (network error, timeout,
	// provider 5xx). Says nothing about the key.
	KeyUnverified KeyStatus = "unverified"
)

// KeyCheckResult is one key's check outcome. Detail is a short human reason
// for anything but valid; it never contains the key.
type KeyCheckResult struct {
	Status KeyStatus `json:"status"`
	Detail string    `json:"detail,omitempty"`
}

// KeyCheck is the result for one stored key, identified like the key list.
type KeyCheck struct {
	ID     string `json:"id"`
	Masked string `json:"masked"`
	KeyCheckResult
}

// tolerantProbe is the save-time rule: only a definitive rejection fails.
func tolerantProbe(r KeyCheckResult) error {
	if r.Status == KeyInvalid {
		return fmt.Errorf("%s", r.Detail)
	}
	return nil
}

// doKeyProbe sends req and maps the answer: 401/403 invalid (unless the body
// says quota), 429 limited, 5xx unverified, anything else valid. A transport
// error is unverified.
func doKeyProbe(httpClient *http.Client, req *http.Request, service, invalidMsg string) KeyCheckResult {
	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Warn("service key validation request failed", "service", service, "error", apperr.RedactURLSecrets(err))
		return KeyCheckResult{Status: KeyUnverified, Detail: "provider unreachable"}
	}
	defer resp.Body.Close()
	msg := providerErrorMessage(io.LimitReader(resp.Body, 64<<10))

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		// Some providers (OMDb) answer 401 when a valid key has used up its
		// quota; that is not a verdict on the key.
		if strings.Contains(strings.ToLower(msg), "limit") {
			return KeyCheckResult{Status: KeyLimited}
		}
		detail := fmt.Sprintf("%s (HTTP %d)", invalidMsg, resp.StatusCode)
		if msg != "" {
			detail += ": " + msg
		}
		return KeyCheckResult{Status: KeyInvalid, Detail: detail}
	case resp.StatusCode == http.StatusTooManyRequests:
		return KeyCheckResult{Status: KeyLimited}
	case resp.StatusCode >= 500:
		return KeyCheckResult{Status: KeyUnverified, Detail: fmt.Sprintf("provider error (HTTP %d)", resp.StatusCode)}
	}
	return KeyCheckResult{Status: KeyValid}
}

// providerErrorMessage pulls a short message out of a JSON error body
// ({"Error": "..."} or {"error"|"message": "..."}); "" if there is none.
func providerErrorMessage(r io.Reader) string {
	var body map[string]any
	if err := json.NewDecoder(r).Decode(&body); err != nil {
		return ""
	}
	for _, k := range []string{"Error", "error", "message", "Message"} {
		if v, ok := body[k].(string); ok && v != "" {
			if len(v) > 120 {
				v = v[:120]
			}
			return v
		}
	}
	return ""
}

// CheckServiceKeyCtx checks one key against its provider and reports all
// three outcomes (unlike ValidateServiceKeyCtx, which accepts unverified).
func CheckServiceKeyCtx(ctx context.Context, service, key string, httpClient *http.Client) KeyCheckResult {
	key = strings.TrimSpace(key)
	if key == "" {
		return KeyCheckResult{Status: KeyInvalid, Detail: "empty key"}
	}
	if err := checkKeyShape(key); err != nil {
		return KeyCheckResult{Status: KeyInvalid, Detail: err.Error()}
	}
	switch service {
	case "tmdb":
		return probeProviderURL(ctx, httpClient, "https://api.themoviedb.org/3/configuration?api_key="+key, "tmdb")
	case "omdb":
		return probeProviderURL(ctx, httpClient, "https://www.omdbapi.com/?apikey="+key+"&i=tt3896198", "omdb")
	case "mdblist":
		return probeProviderURL(ctx, httpClient, "https://api.mdblist.com/tmdb/movie/1?apikey="+key, "mdblist")
	case "fanart":
		return probeProviderURL(ctx, httpClient, "https://webservice.fanart.tv/v3/movies/550?api_key="+key, "fanart")
	case "trakt":
		return probeTraktClientID(ctx, httpClient, key)
	case "tvdb":
		return probeTVDBKey(ctx, httpClient, key)
	}
	return KeyCheckResult{Status: KeyUnverified, Detail: "unknown service"}
}

// CheckStoredKeys checks every key currently held for a service, env-set
// ones included. ok is false for an unknown service.
func (m *ServiceKeyManager) CheckStoredKeys(ctx context.Context, service string, httpClient *http.Client) (results []KeyCheck, ok bool) {
	m.mu.RLock()
	keys, known := m.keysFor(service)
	keys = append([]string(nil), keys...)
	m.mu.RUnlock()
	if !known {
		return nil, false
	}
	results = make([]KeyCheck, 0, len(keys))
	for _, k := range keys {
		results = append(results, KeyCheck{
			ID:             KeyFingerprint(k),
			Masked:         MaskKey(k),
			KeyCheckResult: CheckServiceKeyCtx(ctx, service, k, httpClient),
		})
	}
	return results, true
}
