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
	"regexp"
	"strings"

	"github.com/paketo-buildpacks/packit/v2/cargo"
)

var semeruRepoMap = map[int]string{
	8:  "semeru8-binaries",
	11: "semeru11-binaries",
	17: "semeru17-binaries",
	21: "semeru21-binaries",
	25: "semeru25-binaries",
	27: "semeru27-binaries",
}

func generateOpenJ9(id string, constraint cargo.ConfigMetadataDependencyConstraint, existing []cargo.ConfigMetadataDependency) ([]Dependency, error) {
	imageType := "jdk"
	if id == "jre-eclipse-openj9" {
		imageType = "jre"
	}

	majorVersion, err := extractVersionFromConstraint(constraint.Constraint)
	if err != nil {
		return nil, fmt.Errorf("unable to extract version from constraint %s: %w", constraint.Constraint, err)
	}

	repo, ok := semeruRepoMap[majorVersion]
	if !ok {
		return nil, fmt.Errorf("unsupported Semeru major version: %d", majorVersion)
	}

	release, err := fetchLatestRelease("ibmruntimes", repo)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Semeru release for %s: %w", repo, err)
	}

	javaVersion := extractSemeruJavaVersionFromRelease(release, majorVersion)
	if javaVersion == "" {
		return nil, fmt.Errorf("unable to extract Java version from release %s", release.TagName)
	}

	// Keep the Semeru/OpenJ9 build (e.g. 21.0.12.15 -> 21.0.12+15) so that a
	// rebuild of the same Java version is not treated as a duplicate.
	version := javaVersion
	if fullVersion := extractSemeruFullVersion(release, majorVersion); fullVersion != "" {
		version = normalizeSemeruVersion(fullVersion)
	}

	sourceURL := release.TarballURL
	sourceChecksum := getSourceChecksum(sourceURL, existing)

	var dependencies []Dependency

	for _, pt := range getSupportedPlatformStackTargets() {
		archPattern := "x64"
		if pt.arch == "arm64" {
			archPattern = "aarch64"
		}

		assetURL := findSemeruAsset(release.Assets, imageType, archPattern)
		if assetURL == "" {
			fmt.Printf("Warning: no Semeru asset found for %s %s %s\n", id, version, pt.target)
			continue
		}

		if existingDep := findExistingDependency(existing, id, assetURL); existingDep != nil {
			fmt.Printf("  Using cached metadata for %s %s %s\n", id, version, pt.target)
			d := dependencyFromExisting(existingDep, version, pt.os, pt.arch)
			dependencies = append(dependencies, d)
			continue
		}

		checksum, err := downloadAndCalculateSHA256(assetURL)
		if err != nil {
			fmt.Printf("Warning: failed to calculate checksum for %s %s %s: %v\n", id, version, pt.target, err)
			continue
		}

		purl := fmt.Sprintf("pkg:generic/ibmruntimes/semeru-%s@%s?arch=%s", imageType, javaVersion, pt.arch)

		cpes := []string{generateOracleCPE(javaVersion)}
		// OpenJ9 has CVEs of its own, which scanners only match on its CPE
		openJ9Version, err := fetchOpenJ9Version(assetURL)
		if err != nil {
			fmt.Printf("Warning: no OpenJ9 version for %s %s %s: %v\n", id, version, pt.target, err)
		} else {
			cpes = append(cpes, fmt.Sprintf("cpe:2.3:a:eclipse:openj9:%s:*:*:*:*:*:*:*", openJ9Version))
		}

		name := "Eclipse OpenJ9 " + strings.ToUpper(imageType)

		dep := cargo.ConfigMetadataDependency{
			ID:           id,
			Name:         name,
			Version:      version,
			URI:          assetURL,
			SHA256:       checksum,
			Source:       sourceURL,
			SourceSHA256: sourceChecksum,
			Stacks:       pt.stacks,
			OS:           pt.os,
			Arch:         pt.arch,
			CPEs:         cpes,
			PURL:         purl,
			Licenses:     getLicenses(cargo.ConfigMetadataDependency{}),
		}

		d := createDependency(dep, pt.target)
		dependencies = append(dependencies, d)
	}

	return dependencies, nil
}

var openJ9VersionRE = regexp.MustCompile(`openj9-(\d+(?:\.\d+)+)`)

// fetchOpenJ9Version reads the OpenJ9 version from the metadata file published next to a Semeru archive.
func fetchOpenJ9Version(assetURL string) (string, error) {
	url := assetURL + ".json"
	resp, err := httpClient.Get(url)
	if err != nil {
		return "", fmt.Errorf("unable to get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unable to download %s: %d", url, resp.StatusCode)
	}

	var metadata struct {
		FullVersionOutput string `json:"full_version_output"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return "", fmt.Errorf("unable to decode %s: %w", url, err)
	}

	return extractOpenJ9Version(metadata.FullVersionOutput)
}

// extractOpenJ9Version reads the OpenJ9 version from the output of java -version: (build 25.0.5.0.3+1-openj9-0.63.0, ...
func extractOpenJ9Version(fullVersionOutput string) (string, error) {
	m := openJ9VersionRE.FindStringSubmatch(fullVersionOutput)
	if m == nil {
		return "", fmt.Errorf("no OpenJ9 version in %q", fullVersionOutput)
	}
	return m[1], nil
}

func findSemeruAsset(assets []GitHubAsset, imageType, archPattern string) string {
	for _, asset := range assets {
		if strings.Contains(asset.Name, imageType) &&
			strings.Contains(asset.Name, archPattern) &&
			strings.Contains(asset.Name, "_linux_") &&
			strings.HasSuffix(asset.Name, ".tar.gz") {
			return asset.BrowserDownloadURL
		}
	}
	return ""
}

func extractSemeruJavaVersionFromRelease(release *GitHubRelease, majorVersion int) string {
	for _, asset := range release.Assets {
		if !strings.Contains(asset.Name, "jdk") {
			continue
		}
		if !strings.HasSuffix(asset.Name, ".tar.gz") {
			continue
		}
		version := extractSemeruJavaVersionFromName(asset.Name, majorVersion)
		if version != "" {
			return version
		}
	}
	return extractSemeruJavaVersion(release.TagName, majorVersion)
}

func extractSemeruJavaVersionFromName(name string, majorVersion int) string {
	parts := strings.Split(name, "_")
	for _, part := range parts {
		if part == "linux" {
			continue
		}
		if majorVersion == 8 && strings.HasPrefix(part, "8u") {
			version := strings.TrimPrefix(part, "8u")
			if idx := strings.Index(version, "b"); idx > 0 {
				return fmt.Sprintf("8.0.%s", version[:idx])
			}
			return fmt.Sprintf("8.0.%s", version)
		}
		if majorVersion == 8 && strings.HasPrefix(part, "8.") {
			segs := strings.Split(part, ".")
			if len(segs) >= 3 {
				return fmt.Sprintf("8.0.%s", segs[2])
			}
		}
		if strings.HasPrefix(part, fmt.Sprintf("%d.", majorVersion)) && majorVersion != 8 {
			version := part
			if idx := strings.Index(version, ".0."); idx < 0 {
				if idx := strings.Index(version, ".0"); idx > 0 {
					version = version[:idx]
				}
			}
			segs := strings.Split(version, ".")
			if len(segs) >= 3 {
				return fmt.Sprintf("%s.%s.%s", segs[0], segs[1], segs[2])
			}
		}
	}
	return ""
}

func extractSemeruJavaVersion(tagName string, majorVersion int) string {
	if majorVersion == 8 {
		if strings.HasPrefix(tagName, "jdk8u") {
			version := strings.TrimPrefix(tagName, "jdk8u")
			if idx := strings.Index(version, "-"); idx > 0 {
				version = version[:idx]
			}
			return fmt.Sprintf("8.0.%s", version)
		}
		if strings.HasPrefix(tagName, "jdk-8.") {
			version := strings.TrimPrefix(tagName, "jdk-")
			parts := strings.Split(version, ".")
			if len(parts) >= 3 {
				return fmt.Sprintf("8.0.%s", parts[2])
			}
		}
	} else {
		if strings.HasPrefix(tagName, "jdk-") {
			version := strings.TrimPrefix(tagName, "jdk-")
			parts := strings.Split(version, ".")
			if len(parts) >= 3 {
				patch := parts[2]
				if idx := strings.IndexAny(patch, "+_"); idx > 0 {
					patch = patch[:idx]
				}
				return fmt.Sprintf("%s.%s.%s", parts[0], parts[1], patch)
			}
		}
	}
	return ""
}

// semeruVersionPattern matches the version tokens used in Semeru release tags,
// asset names, and the older 8u-based naming, e.g. 21.0.12.15 or 8u472b08.
var semeruVersionPattern = regexp.MustCompile(`\d+\.\d+\.\d+(?:\.\d+)*|\d+u\d+(?:b\d+)?`)

// extractSemeruFullVersion returns the complete version, including the
// Semeru/OpenJ9 build, from the release's JDK asset name or tag.
func extractSemeruFullVersion(release *GitHubRelease, majorVersion int) string {
	for _, asset := range release.Assets {
		if !strings.Contains(asset.Name, "jdk") || !strings.HasSuffix(asset.Name, ".tar.gz") {
			continue
		}
		for _, part := range strings.Split(strings.TrimSuffix(asset.Name, ".tar.gz"), "_") {
			if version := semeruVersionForMajor(part, majorVersion); version != "" {
				return version
			}
		}
	}

	for _, part := range strings.Split(release.TagName, "_") {
		if version := semeruVersionForMajor(part, majorVersion); version != "" {
			return version
		}
	}

	return ""
}

func semeruVersionForMajor(value string, majorVersion int) string {
	for _, candidate := range semeruVersionPattern.FindAllString(value, -1) {
		if majorVersion == 8 {
			if java8Pattern.MatchString(candidate) || strings.HasPrefix(candidate, "8.") {
				return candidate
			}
			continue
		}

		if strings.HasPrefix(candidate, fmt.Sprintf("%d.", majorVersion)) {
			return candidate
		}
	}

	return ""
}

// normalizeSemeruVersion converts a Semeru version into a semver version,
// keeping the Semeru/OpenJ9 build as build metadata.
//
//	21.0.12.15 -> 21.0.12+15
//	8.0.504.5  -> 8.0.504+5
//	8u472b08   -> 8.0.472+8
func normalizeSemeruVersion(rawVersion string) string {
	if matches := java8Pattern.FindStringSubmatch(rawVersion); matches != nil {
		build := ""
		if _, after, ok := strings.Cut(rawVersion, "b"); ok {
			build = after
		}
		return withBuildMetadata(fmt.Sprintf("8.0.%s", matches[2]), build)
	}

	return vendorVersionToSemver(rawVersion)
}
