package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"openposterdb/internal/httpx"
)

// maxBodyQuery caps the JSON body of a body-carried preview request.
const maxBodyQuery = 256 << 10

// QueryFromBody lets the settings-page preview endpoints take their render
// params in a JSON POST body instead of a long query string. A reverse proxy
// with an auth subrequest (nginx auth_request + Authelia) copies the full URL
// into a header, and the layout + colours JSON exceeds typical header limits
// (Authelia's default read buffer is 4 KB). The body is folded into the URL
// query and the request handled as a GET, so the handlers are unchanged.
// Plain GETs pass through untouched.
func QueryFromBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			next.ServeHTTP(w, req)
			return
		}
		var params map[string]any
		body := http.MaxBytesReader(w, req.Body, maxBodyQuery)
		if err := json.NewDecoder(body).Decode(&params); err != nil && !errors.Is(err, io.EOF) {
			httpx.WriteError(w, 400, "Invalid JSON body")
			return
		}
		q := url.Values{}
		for k, v := range params {
			switch t := v.(type) {
			case string:
				q.Set(k, t)
			case float64, bool:
				q.Set(k, fmt.Sprint(t))
			case nil:
			default:
				httpx.WriteError(w, 400, "Parameter "+k+" must be a string, number, or boolean")
				return
			}
		}
		req2 := req.Clone(req.Context())
		req2.Method = http.MethodGet
		req2.Body = http.NoBody
		req2.ContentLength = 0
		req2.URL.RawQuery = q.Encode()
		next.ServeHTTP(w, req2)
	})
}
