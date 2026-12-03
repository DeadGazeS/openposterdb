package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"
)

const (
	updateRepo        = "DeadGazeS/openposterdb"
	updateImage       = "deadgazes/openposterdb"
	updatePackagesURL = "https://github.com/DeadGazeS/openposterdb/pkgs/container/openposterdb"

	// The unauthenticated GitHub API allows 60 requests/hour per IP: one
	// answer serves every admin session, and a failure is retried sooner than
	// a success but never on every page load.
	updateCheckOKTTL   = 30 * time.Minute
	updateCheckFailTTL = 5 * time.Minute
)

var testingVersionRE = regexp.MustCompile(`-testing-([0-9a-f]{7,40})$`)

// testingSha returns the commit of a `<base>-testing-<sha>` build (what
// docker-build.yml stamps on images of the testing branch), "" otherwise.
func testingSha(version string) string {
	if m := testingVersionRE.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return ""
}

// UpdateInfo is what the admin UI shows next to the version.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Latest    string `json:"latest,omitempty"`
	URL       string `json:"url,omitempty"`
}

// UpdateChecker tells a testing build whether a newer testing image exists.
// Testing has no GitHub Release: every push to the branch builds an image
// tagged with its 7-character commit, so "newer" means the branch is ahead of
// this build's commit AND the image for the branch head is already in the
// registry (no badge for an image that is still building). Release builds
// check GitHub Releases in the browser and never reach the network here.
type UpdateChecker struct {
	client       *http.Client
	version      string
	githubBase   string
	registryBase string
	now          func() time.Time

	mu     sync.Mutex
	cached UpdateInfo
	until  time.Time
}

func NewUpdateChecker(client *http.Client, version string) *UpdateChecker {
	return &UpdateChecker{
		client:       client,
		version:      version,
		githubBase:   "https://api.github.com",
		registryBase: "https://ghcr.io",
		now:          time.Now,
	}
}

// Check never returns an error: any failure means "no badge", remembered for
// updateCheckFailTTL.
func (u *UpdateChecker) Check(ctx context.Context) UpdateInfo {
	sha := testingSha(u.version)
	if sha == "" {
		return UpdateInfo{}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.now().Before(u.until) {
		return u.cached
	}
	// Detached: one caller closing its tab must not cache a failure for all.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	info, err := u.check(ctx, sha)
	if err != nil {
		slog.Debug("update check failed", "error", err)
		u.cached, u.until = UpdateInfo{}, u.now().Add(updateCheckFailTTL)
		return u.cached
	}
	u.cached, u.until = info, u.now().Add(updateCheckOKTTL)
	return u.cached
}

func (u *UpdateChecker) check(ctx context.Context, sha string) (UpdateInfo, error) {
	var cmp struct {
		Status  string `json:"status"`
		AheadBy int    `json:"ahead_by"`
	}
	if err := u.getJSON(ctx, fmt.Sprintf("%s/repos/%s/compare/%s...testing?per_page=1", u.githubBase, updateRepo, sha), &cmp); err != nil {
		return UpdateInfo{}, err
	}
	if cmp.Status != "ahead" || cmp.AheadBy <= 0 {
		return UpdateInfo{}, nil
	}
	var head struct {
		Sha string `json:"sha"`
	}
	if err := u.getJSON(ctx, fmt.Sprintf("%s/repos/%s/commits/testing", u.githubBase, updateRepo), &head); err != nil {
		return UpdateInfo{}, err
	}
	if len(head.Sha) < 7 {
		return UpdateInfo{}, fmt.Errorf("unexpected head sha %q", head.Sha)
	}
	exists, err := u.imageExists(ctx, head.Sha[:7])
	if err != nil || !exists {
		return UpdateInfo{}, err
	}
	return UpdateInfo{Available: true, Latest: fmt.Sprintf("testing +%d", cmp.AheadBy), URL: updatePackagesURL}, nil
}

// imageExists asks the registry whether the image tagged `tag` is published,
// with the anonymous pull token GHCR hands out for public packages.
func (u *UpdateChecker) imageExists(ctx context.Context, tag string) (bool, error) {
	var tok struct {
		Token string `json:"token"`
	}
	tokenURL := fmt.Sprintf("%s/token?scope=%s", u.registryBase, url.QueryEscape("repository:"+updateImage+":pull"))
	if err := u.getJSON(ctx, tokenURL, &tok); err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fmt.Sprintf("%s/v2/%s/manifests/%s", u.registryBase, updateImage, tag), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	req.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json")
	req.Header.Set("User-Agent", UserAgent())
	resp, err := u.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("registry answered %d", resp.StatusCode)
}

func (u *UpdateChecker) getJSON(ctx context.Context, target string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", UserAgent())
	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", req.URL.Host, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
