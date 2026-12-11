package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
	"golang.org/x/mod/semver"
)

const (
	releasesAPI      = "https://api.github.com/repos/cozybadgerde/cress/releases"
	releaseURL       = "https://github.com/cozybadgerde/cress/releases/tag/"
	releasesPerPage  = 100
	maxReleasePages  = 100
	maxResponseBytes = 2 << 20
	releaseTimeout   = 20 * time.Second
)

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
}

func showVersion(ctx context.Context, cmd *cli.Command, deps Deps) error {
	if cmd.Args().Present() {
		return fmt.Errorf("version accepts no arguments")
	}
	if !cmd.Bool("check") {
		if _, err := fmt.Fprintf(cmd.Root().Writer, "cress version %s\n", deps.Version); err != nil {
			return fmt.Errorf("report version: %w", err)
		}
		return nil
	}
	if deps.DisableVersionCheck {
		return fmt.Errorf("release checks are disabled in this build; update the container image instead")
	}

	ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
	defer cancel()
	client := &http.Client{Timeout: releaseTimeout, Transport: deps.VersionCheckTransport}
	latest, err := findLatestRelease(ctx, client)
	if err != nil {
		return fmt.Errorf("check Cress releases: %w", err)
	}

	comparison := "Cannot compare the installed version."
	installed := deps.Version
	if !strings.HasPrefix(installed, "v") {
		installed = "v" + installed
	}
	if isFullVersion(installed) {
		if semver.Compare(latest, installed) > 0 {
			comparison = "A newer stable release is available."
		} else {
			comparison = "No newer stable release is available."
		}
	}
	if _, err := fmt.Fprintf(cmd.Root().Writer, "Installed: %s\nLatest stable: %s\nRelease: %s%s\n%s\n",
		deps.Version, latest, releaseURL, url.PathEscape(latest), comparison); err != nil {
		return fmt.Errorf("report release check: %w", err)
	}
	return nil
}

func findLatestRelease(ctx context.Context, client *http.Client) (string, error) {
	latest := ""
	for page := 1; page <= maxReleasePages; page++ {
		releases, err := fetchReleasePage(ctx, client, page)
		if err != nil {
			return "", err
		}
		for _, release := range releases {
			if release.Draft == nil || release.Prerelease == nil {
				return "", fmt.Errorf("release response is missing publication status")
			}
			if *release.Draft || *release.Prerelease || !isFullVersion(release.Tag) ||
				semver.Prerelease(release.Tag) != "" {
				continue
			}
			comparison := semver.Compare(release.Tag, latest)
			if latest == "" || comparison > 0 || (comparison == 0 && release.Tag > latest) {
				latest = release.Tag
			}
		}
		if len(releases) < releasesPerPage {
			if latest == "" {
				return "", fmt.Errorf("no published stable Cress release found")
			}
			return latest, nil
		}
	}
	return "", fmt.Errorf("release listing exceeded %d pages", maxReleasePages)
}

func fetchReleasePage(ctx context.Context, client *http.Client, page int) ([]githubRelease, error) {
	endpoint := fmt.Sprintf("%s?per_page=%d&page=%d", releasesAPI, releasesPerPage, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "cress")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request release page %d: %w", page, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("request release page %d: GitHub returned %s", page, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read release page %d: %w", page, err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("release page %d exceeds the response size limit", page)
	}
	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil || releases == nil || len(releases) > releasesPerPage {
		return nil, fmt.Errorf("invalid release response on page %d", page)
	}
	return releases, nil
}

func isFullVersion(version string) bool {
	if !semver.IsValid(version) {
		return false
	}
	core := strings.SplitN(strings.SplitN(version, "+", 2)[0], "-", 2)[0]
	return strings.Count(core, ".") == 2
}
