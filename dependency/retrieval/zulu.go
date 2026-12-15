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
	"strings"

	"github.com/paketo-buildpacks/packit/v2/cargo"
)

// AzulPackage represents Azul metadata API response
type AzulPackage struct {
	PackageUUID        string `json:"package_uuid"`
	Name               string `json:"name"`
	JavaVersion        []int  `json:"java_version"`
	OpenJDKBuildNumber int    `json:"openjdk_build_number"`
	Latest             bool   `json:"latest"`
	DownloadURL        string `json:"download_url"`
	SHA256Hash         string `json:"sha256_hash"`
	Architecture       string `json:"arch"`
	OS                 string `json:"os"`
	SupportTerm        string `json:"support_term"`
	PackageType        string `json:"package_type"`
}

func generateZulu(id string, constraint cargo.ConfigMetadataDependencyConstraint, existing []cargo.ConfigMetadataDependency) ([]Dependency, error) {
	imageType := "jdk"
	if id == "jre-azul-zulu" {
		imageType = "jre"
	}

	majorVersion, err := extractVersionFromConstraint(constraint.Constraint)
	if err != nil {
		return nil, fmt.Errorf("skipping Azul Zulu version %s: %w", constraint.Constraint, err)
	}

	platformTargets := getSupportedPlatformStackTargets()
	ch := make(chan *Dependency, len(platformTargets))

	for _, pt := range platformTargets {
		go func(pt PlatformStackTarget) {
			azulArch := toAzulArch(pt.arch)

			apiURL := fmt.Sprintf(
				"https://api.azul.com/metadata/v1/zulu/packages/?java_version=%d&arch=%s&os=linux&java_package_type=%s&javafx_bundled=false&crac_supported=false&latest=true&release_status=ga&availability_status=CA&certifications=tck&page=1&page_size=100",
				majorVersion,
				azulArch,
				imageType,
			)

			packages, err := fetchAzulPackages(apiURL)
			if err != nil {
				fmt.Printf("Warning: failed to fetch Azul packages for %s: %v\n", id, err)
				ch <- nil
				return
			}

			// the API returns every archive format, so select the tar.gz rather
			// than assuming the first result is usable
			pkg, ok := findAzulPackage(packages, imageType)
			if !ok {
				fmt.Printf("Warning: no Azul Zulu archive found for %s %s\n", id, pt.target)
				ch <- nil
				return
			}

			// the package list omits sha256_hash, so fetch the package details
			if pkg.SHA256Hash == "" && pkg.PackageUUID != "" {
				details, err := fetchAzulPackage(fmt.Sprintf("https://api.azul.com/metadata/v1/zulu/packages/%s", pkg.PackageUUID))
				if err != nil {
					fmt.Printf("Warning: failed to fetch Azul package details for %s %s: %v\n", id, pt.target, err)
					ch <- nil
					return
				}
				pkg = details
			}

			if pkg.SHA256Hash == "" {
				fmt.Printf("Warning: no sha256 checksum published for Azul Zulu %s %s\n", id, pt.target)
				ch <- nil
				return
			}

			extractedVersion := extractAzulVersion(pkg.JavaVersion)
			if extractedVersion == "" {
				ch <- nil
				return
			}

			version := azulVersion(extractedVersion, pkg.JavaVersion, pkg.OpenJDKBuildNumber)

			if existingDep := findExistingDependency(existing, id, pkg.DownloadURL); existingDep != nil {
				fmt.Printf("  Using cached metadata for %s %s %s\n", id, version, pt.target)
				d := dependencyFromExisting(existingDep, version, pt.os, pt.arch)
				ch <- &d
				return
			}

			purl := fmt.Sprintf("pkg:generic/azul-zulu-%s@%s?arch=%s", imageType, extractedVersion, pt.arch)

			// extractedVersion stops at the third element, a patch release has more: 17.0.21.1
			javaVersion := extractedVersion
			for _, element := range pkg.JavaVersion[3:] {
				javaVersion = fmt.Sprintf("%s.%d", javaVersion, element)
			}
			cpe := generateOracleCPE(javaVersion)

			dep := cargo.ConfigMetadataDependency{
				ID:       id,
				Name:     "Azul Zulu " + strings.ToUpper(imageType),
				Version:  version,
				URI:      pkg.DownloadURL,
				SHA256:   pkg.SHA256Hash,
				Stacks:   pt.stacks,
				OS:       pt.os,
				Arch:     pt.arch,
				CPEs:     []string{cpe},
				PURL:     purl,
				Licenses: getLicenses(cargo.ConfigMetadataDependency{}),
			}

			d := createDependency(dep, pt.target)
			ch <- &d
		}(pt)
	}

	var dependencies []Dependency
	for range platformTargets {
		if d := <-ch; d != nil {
			dependencies = append(dependencies, *d)
		}
	}

	return dependencies, nil
}

func fetchAzulPackages(url string) ([]AzulPackage, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Azul API returned status %d", resp.StatusCode)
	}

	var packages []AzulPackage
	if err := json.NewDecoder(resp.Body).Decode(&packages); err != nil {
		return nil, err
	}

	return packages, nil
}

func fetchAzulPackage(url string) (AzulPackage, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return AzulPackage{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return AzulPackage{}, fmt.Errorf("Azul API returned status %d", resp.StatusCode)
	}

	var pkg AzulPackage
	if err := json.NewDecoder(resp.Body).Decode(&pkg); err != nil {
		return AzulPackage{}, err
	}

	return pkg, nil
}

func findAzulPackage(packages []AzulPackage, imageType string) (AzulPackage, bool) {
	for _, pkg := range packages {
		if !strings.HasSuffix(pkg.Name, ".tar.gz") {
			continue
		}
		if strings.Contains(pkg.Name, "musl") {
			continue
		}
		if !strings.Contains(pkg.Name, "-"+imageType) {
			continue
		}
		return pkg, true
	}

	return AzulPackage{}, false
}

// azulVersion records the update components of an Azul Java version (11.0.33.1)
// and the OpenJDK build number as build metadata. The update is padded to two
// components so that 11.0.33.1 build 1 (+1.0.1) sorts after 11.0.33 build 10
// (+0.0.10).
func azulVersion(version string, javaVersion []int, buildNumber int) string {
	metadata := append([]int{}, javaVersion[3:]...)
	for len(metadata) < 2 {
		metadata = append(metadata, 0)
	}
	metadata = append(metadata, buildNumber)

	return withBuildMetadata(version, strings.Trim(fmt.Sprint(metadata), "[]"))
}

func extractAzulVersion(javaVersion []int) string {
	if len(javaVersion) < 3 {
		return ""
	}

	major := javaVersion[0]
	minor := javaVersion[1]
	security := javaVersion[2]

	if major == 1 && minor == 8 {
		return fmt.Sprintf("8.0.%d", security)
	}

	return fmt.Sprintf("%d.%d.%d", major, minor, security)
}
