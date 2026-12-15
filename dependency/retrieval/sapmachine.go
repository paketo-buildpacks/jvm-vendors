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
	"fmt"
	"strings"
	"time"

	"github.com/paketo-buildpacks/packit/v2/cargo"
)

func generateSapMachine(id string, constraint cargo.ConfigMetadataDependencyConstraint, existing []cargo.ConfigMetadataDependency) ([]Dependency, error) {
	imageType := "jdk"
	if id == "jre-sap-machine" {
		imageType = "jre"
	}

	majorVersion, err := extractVersionFromConstraint(constraint.Constraint)
	if err != nil {
		return nil, fmt.Errorf("unable to extract version from constraint %s: %w", constraint.Constraint, err)
	}

	// the initial GA of a feature release is tagged without a patch component
	// (e.g. "sapmachine-27"), later ones carry it (e.g. "sapmachine-27.0.1")
	release, err := fetchLatestReleaseMatching("SAP", "SapMachine",
		[]string{
			fmt.Sprintf("sapmachine-%d.", majorVersion),
			fmt.Sprintf("sapmachine-%d", majorVersion),
		})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch SapMachine release: %w", err)
	}

	rawSapVersion := extractSapMachineVersion(release.TagName)
	if rawSapVersion == "" {
		return nil, fmt.Errorf("unable to extract version from tag %s", release.TagName)
	}

	// keep the SapMachine build (e.g. 21.0.13.0.3 -> 21.0.13+0.3) so that a
	// rebuild of the same Java version is not treated as a duplicate
	sapVersion := vendorVersionToSemver(rawSapVersion)

	deprecationDate := calculateSapMachineDeprecationDate(majorVersion)

	sourceURL := release.TarballURL
	sourceChecksum := getSourceChecksum(sourceURL, existing)

	var dependencies []Dependency

	for _, pt := range getSupportedPlatformStackTargets() {
		archSuffix := "x64"
		if pt.arch == "arm64" {
			archSuffix = "aarch64"
		}

		assetURL := findSapMachineAsset(release.Assets, imageType, archSuffix)
		if assetURL == "" {
			// SapMachine does not publish every platform for every release (e.g.
			// there are no linux-arm64 archives for Java 17), so this is expected
			// rather than a failure.
			fmt.Printf("  Skipping %s %s: no SapMachine archive published for this platform\n", id, pt.target)
			continue
		}

		if existingDep := findExistingDependency(existing, id, assetURL); existingDep != nil {
			fmt.Printf("  Using cached metadata for %s %s %s\n", id, sapVersion, pt.target)
			d := dependencyFromExisting(existingDep, sapVersion, pt.os, pt.arch)
			dependencies = append(dependencies, d)
			continue
		}

		checksum, err := downloadAndCalculateSHA256(assetURL)
		if err != nil {
			fmt.Printf("Warning: failed to calculate checksum for %s %s %s: %v\n", id, sapVersion, pt.target, err)
			continue
		}

		purl := fmt.Sprintf("pkg:generic/sap-machine-%s@%s?arch=%s", imageType, rawSapVersion, pt.arch)

		cpe := generateOracleCPE(rawSapVersion)

		name := "SapMachine " + strings.ToUpper(imageType)

		dep := cargo.ConfigMetadataDependency{
			ID:              id,
			Name:            name,
			Version:         sapVersion,
			URI:             assetURL,
			SHA256:          checksum,
			Source:          sourceURL,
			SourceSHA256:    sourceChecksum,
			Stacks:          pt.stacks,
			OS:              pt.os,
			Arch:            pt.arch,
			CPEs:            []string{cpe},
			PURL:            purl,
			Licenses:        getLicenses(cargo.ConfigMetadataDependency{}),
			DeprecationDate: deprecationDate,
		}

		d := createDependency(dep, pt.target)
		dependencies = append(dependencies, d)
	}

	return dependencies, nil
}

func findSapMachineAsset(assets []GitHubAsset, imageType, archPattern string) string {
	expectedSuffix := fmt.Sprintf("linux-%s_bin.tar.gz", archPattern)
	for _, asset := range assets {
		if strings.Contains(asset.Name, imageType) &&
			strings.HasSuffix(asset.Name, expectedSuffix) {
			return asset.BrowserDownloadURL
		}
	}
	return ""
}

func extractSapMachineVersion(tagName string) string {
	return strings.TrimPrefix(tagName, "sapmachine-")
}

func calculateSapMachineDeprecationDate(majorVersion int) *time.Time {
	switch majorVersion {
	case 17:
		t := time.Date(2029, 9, 30, 0, 0, 0, 0, time.UTC)
		return &t
	case 21:
		t := time.Date(2031, 9, 30, 0, 0, 0, 0, time.UTC)
		return &t
	default:
		return nil
	}
}
