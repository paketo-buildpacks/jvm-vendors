// Copyright 2018-2026 the original author or authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// githubToken is optional. Setting GITHUB_TOKEN raises the GitHub API rate limit
// from 60 requests per hour to 5,000, which the retrieval can otherwise exceed.
var githubToken = os.Getenv("GITHUB_TOKEN")

func githubGet(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	if githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+githubToken)
	}

	return httpClient.Do(req)
}

// GitHubAsset represents a release asset from the GitHub API
type GitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// GitHubRelease represents a GitHub API release response
type GitHubRelease struct {
	TagName    string        `json:"tag_name"`
	Name       string        `json:"name"`
	Prerelease bool          `json:"prerelease"`
	Assets     []GitHubAsset `json:"assets"`
	TarballURL string        `json:"tarball_url"`
}

func fetchLatestRelease(org, repo string) (*GitHubRelease, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", org, repo)

	resp, err := githubGet(url)
	if err != nil {
		return nil, fmt.Errorf("unable to get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, fmt.Errorf("unable to decode payload: %w", err)
	}

	return &release, nil
}

func fetchLatestReleaseMatching(org, repo string, tagPrefixes []string) (*GitHubRelease, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases?per_page=100", org, repo)

	resp, err := githubGet(url)
	if err != nil {
		return nil, fmt.Errorf("unable to get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var releases []GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("unable to decode payload: %w", err)
	}

	for _, release := range releases {
		if release.Prerelease {
			continue
		}
		for _, prefix := range tagPrefixes {
			if strings.HasPrefix(release.TagName, prefix) {
				return &release, nil
			}
		}
	}

	return nil, fmt.Errorf("no release found matching prefixes %v in %s/%s", tagPrefixes, org, repo)
}
