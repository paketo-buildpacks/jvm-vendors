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
	"slices"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/paketo-buildpacks/packit/v2/cargo"
)

func TestUnitVendorVersionToSemver(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "plain version", in: "21.0.13", want: "21.0.13"},
		{name: "four components", in: "21.0.13.0.11", want: "21.0.13+0.11"},
		{name: "graalvm version", in: "25.4.4.1.1", want: "25.4.4+1.1"},
		{name: "existing build metadata", in: "17.0.21+9", want: "17.0.21+9"},
		{name: "adoptium lts metadata", in: "21.0.13+9.0.LTS", want: "21.0.13+9.0.LTS"},
		{name: "ga release", in: "28+21", want: "28+21"},
		{name: "sapmachine version", in: "21.0.13.0.3", want: "21.0.13+0.3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := vendorVersionToSemver(tc.in); got != tc.want {
				t.Errorf("vendorVersionToSemver(%q) = %q, want %q", tc.in, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitGenerateOracleCPE(t *testing.T) {
	for version, want := range map[string]string{
		"17.0.21":       "cpe:2.3:a:oracle:jdk:17.0.21:*:*:*:*:*:*:*",
		"17.0.21.1":     "cpe:2.3:a:oracle:jdk:17.0.21.1:*:*:*:*:*:*:*",
		"17.0.21.1+2":   "cpe:2.3:a:oracle:jdk:17.0.21.1:*:*:*:*:*:*:*",
		"17.0.21.0":     "cpe:2.3:a:oracle:jdk:17.0.21:*:*:*:*:*:*:*",
		"21.0.13.0.3+5": "cpe:2.3:a:oracle:jdk:21.0.13.0.3:*:*:*:*:*:*:*",
		"27.0.0":        "cpe:2.3:a:oracle:jdk:27.0.0:*:*:*:*:*:*:*",
		"8.0.514":       "cpe:2.3:a:oracle:jdk:1.8.0:update514:*:*:*:*:*:*",
		"8.0.514.0":     "cpe:2.3:a:oracle:jdk:1.8.0:update514:*:*:*:*:*:*",
		"8.0.514+1":     "cpe:2.3:a:oracle:jdk:1.8.0:update514:*:*:*:*:*:*",
	} {
		if got := generateOracleCPE(version); got != want {
			t.Errorf("generateOracleCPE(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestUnitGraalVMJDKVersion(t *testing.T) {
	testCases := []struct{ assetURL, tagVersion, expected string }{
		{"https://github.com/graalvm/graalvm-ce-builds/releases/download/graal-25.6.5.1/graalvm-community-jdk-25i6-25.0.5.1_linux-x64_bin.tar.gz", "25.6.5.1", "25.0.5.1"},
		{"https://github.com/graalvm/graalvm-ce-builds/releases/download/jdk-21.0.2/graalvm-community-jdk-21.0.2_linux-aarch64_bin.tar.gz", "21.0.2", "21.0.2"},
		{"https://example.com/graalvm.tar.gz", "25.6.5.1", "25.6.5.1"},
	}

	for _, tc := range testCases {
		t.Run(tc.assetURL, func(t *testing.T) {
			if actual := graalVMJDKVersion(tc.assetURL, tc.tagVersion); actual != tc.expected {
				t.Errorf("graalVMJDKVersion(%q, %q) = %q, want %q", tc.assetURL, tc.tagVersion, actual, tc.expected)
			}
		})
	}
}

func TestUnitCorrettoVersionToSemver(t *testing.T) {
	for _, tc := range []struct {
		name  string
		in    string
		major int
		want  string
	}{
		{name: "java 8", in: "8.512.09.1", major: 8, want: "8.0.512+9.1"},
		{name: "java 11", in: "11.0.33.0.10", major: 11, want: "11.0.33+0.10"},
		{name: "java 21", in: "21.0.13.0.11", major: 21, want: "21.0.13+0.11"},
		{name: "java 27", in: "27.0.1.0.11", major: 27, want: "27.0.1+0.11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := correttoVersionToSemver(tc.in, tc.major)
			if got != tc.want {
				t.Errorf("correttoVersionToSemver(%q, %d) = %q, want %q", tc.in, tc.major, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitNormalizeLibericaVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "java 8", in: "8u513+9", want: "8.0.513+9"},
		{name: "java 11", in: "11.0.33.0.3+7", want: "11.0.33+0.3.7"},
		{name: "java 21", in: "21.0.13.0.3+5", want: "21.0.13+0.3.5"},
		{name: "nik component", in: "21.0.12.1+2", want: "21.0.12+1.2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeLibericaVersion(tc.in)
			if got != tc.want {
				t.Errorf("normalizeLibericaVersion(%q) = %q, want %q", tc.in, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitExtractOpenJ9Version(t *testing.T) {
	testCases := []struct{ output, expected string }{
		{"Eclipse OpenJ9 VM 25.0.5.0 (build 25.0.5.0.3+1-openj9-0.63.0, JRE 25 Linux amd64-64-Bit Compressed References 20261024_392 (JIT enabled, AOT enabled)", "0.63.0"},
		{"Eclipse OpenJ9 VM (build 1.8.0_512-b09-openj9-0.63.0.1, JRE 1.8.0 Linux amd64-64-Bit Compressed References 20261103_1667 (JIT enabled, AOT enabled)", "0.63.0.1"},
		{"OpenJDK 64-Bit Server VM (build 25.0.5+10-LTS, mixed mode)", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.expected, func(t *testing.T) {
			actual, err := extractOpenJ9Version(tc.output)
			if actual != tc.expected || (err == nil) != (tc.expected != "") {
				t.Errorf("extractOpenJ9Version(%q) = %q, %v, want %q", tc.output, actual, err, tc.expected)
			}
		})
	}
}

func TestUnitNormalizeSemeruVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "java 8 new style", in: "8.0.504.5", want: "8.0.504+5"},
		{name: "java 8 legacy style", in: "8u472b08", want: "8.0.472+8"},
		{name: "java 21", in: "21.0.12.15", want: "21.0.12+15"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeSemeruVersion(tc.in)
			if got != tc.want {
				t.Errorf("normalizeSemeruVersion(%q) = %q, want %q", tc.in, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitAdoptiumVersionToSemver(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{name: "java 8", in: "8.0.504+1", want: "8.0.504+1"},
		{name: "java 8 legacy", in: "8u432-b06", want: "8.0.432"},
		{name: "java 17", in: "17.0.21+9", want: "17.0.21+9"},
		{name: "java 21", in: "21.0.13+9.0.LTS", want: "21.0.13+9.0.LTS"},
		{name: "dashed build", in: "27.0.1-8", want: "27.0.1+8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := adoptiumVersionToSemver(tc.in)
			if got != tc.want {
				t.Errorf("adoptiumVersionToSemver(%q) = %q, want %q", tc.in, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitExtractDragonwellJavaVersion(t *testing.T) {
	for _, tc := range []struct {
		tag   string
		major int
		want  string
	}{
		{"dragonwell-standard-8.30.29_jdk8u502-ga", 8, "8.0.502"},
		{"dragonwell-standard-21.0.12.0.12+8_jdk-21.0.12-ga", 21, "21.0.12"},
		{"dragonwell-standard-17.0.21.1.22+2_jdk-17.0.21.1-ga", 17, "17.0.21.1"},
	} {
		if got := extractDragonwellJavaVersion(tc.tag, tc.major); got != tc.want {
			t.Errorf("extractDragonwellJavaVersion(%q, %d) = %q, want %q", tc.tag, tc.major, got, tc.want)
		}
	}
}

func TestUnitDragonwellVersion(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tag   string
		major int
		java  string
		want  string
	}{
		{
			name:  "java 8",
			tag:   "dragonwell-standard-8.30.29_jdk8u502-ga",
			major: 8,
			java:  "8.0.502",
			want:  "8.0.502+30.29",
		},
		{
			name:  "java 21",
			tag:   "dragonwell-standard-21.0.12.0.12+8_jdk-21.0.12-ga",
			major: 21,
			java:  "21.0.12",
			want:  "21.0.12+0.12.8",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := dragonwellVersion(tc.tag, tc.major, tc.java)
			if got != tc.want {
				t.Errorf("dragonwellVersion(%q, %d, %q) = %q, want %q", tc.tag, tc.major, tc.java, got, tc.want)
			}
			assertValidSemver(t, tc.want)
		})
	}
}

func TestUnitFindDragonwellAsset(t *testing.T) {
	var assets []GitHubAsset
	for _, name := range []string{
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_aarch64_linux-jmods.tar.gz",
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_aarch64_linux.tar.gz",
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_x64_alpine-linux.tar.gz",
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_x64_linux-jmods.tar.gz",
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_x64_linux.tar.gz",
		"Alibaba_Dragonwell_Standard_25.0.5.1.6.2_x64_linux.tar.gz.sha256.txt",
	} {
		assets = append(assets, GitHubAsset{Name: name})
	}

	for arch, want := range map[string]string{
		"x64":     "Alibaba_Dragonwell_Standard_25.0.5.1.6.2_x64_linux.tar.gz",
		"aarch64": "Alibaba_Dragonwell_Standard_25.0.5.1.6.2_aarch64_linux.tar.gz",
	} {
		if got := findDragonwellAsset(assets, arch); got == nil || got.Name != want {
			t.Errorf("findDragonwellAsset(%q) = %v, want %q", arch, got, want)
		}
	}

	if got := findDragonwellAsset(assets, "riscv64"); got != nil {
		t.Errorf("findDragonwellAsset(riscv64) = %v, want nil", got)
	}
}

func TestUnitNormalizeFoojayArch(t *testing.T) {
	for _, tc := range []struct {
		in     string
		want   string
		wantOK bool
	}{
		{in: "x64", want: "amd64", wantOK: true},
		{in: "amd64", want: "amd64", wantOK: true},
		{in: "aarch64", want: "arm64", wantOK: true},
		{in: "arm64", want: "arm64", wantOK: true},
		{in: "ppc64le", wantOK: false},
		{in: "", wantOK: false},
	} {
		got, ok := normalizeFoojayArch(tc.in)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("normalizeFoojayArch(%q) = %q/%v, want %q/%v", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestUnitNewerFoojayPackage(t *testing.T) {
	newer := FoojayPackage{JavaVersion: "25.0.5"}
	older := FoojayPackage{JavaVersion: "25.0.4.1"}

	if !newerFoojayPackage(newer, older) {
		t.Error("expected 25.0.5 to be newer than 25.0.4.1")
	}
	if newerFoojayPackage(older, newer) {
		t.Error("expected 25.0.4.1 not to be newer than 25.0.5")
	}
}

func TestUnitFindAzulPackage(t *testing.T) {
	packages := []AzulPackage{
		{Name: "zulu21.54.109-ca-jdk21.0.13.0.3-linux.x86_64.rpm"},
		{Name: "zulu21.54.109-ca-jdk21.0.13.0.3-linux_x64.zip"},
		{Name: "zulu21.54.109-ca-jre21.0.13.0.3-linux_x64.tar.gz"},
		{Name: "zulu21.54.109-ca-jdk21.0.13.0.3-linux_musl_x64.tar.gz"},
		{Name: "zulu21.54.109-ca-jdk21.0.13.0.3-linux_x64.tar.gz"},
	}

	pkg, ok := findAzulPackage(packages, "jdk")
	if !ok {
		t.Fatal("expected to find a jdk tar.gz package")
	}
	if pkg.Name != "zulu21.54.109-ca-jdk21.0.13.0.3-linux_x64.tar.gz" {
		t.Errorf("findAzulPackage returned %q", pkg.Name)
	}

	if _, ok := findAzulPackage(packages, "jre"); !ok {
		t.Error("expected to find a jre tar.gz package")
	}
}

func TestUnitAzulVersion(t *testing.T) {
	for _, tc := range []struct {
		javaVersion []int
		build       int
		want        string
	}{
		{[]int{11, 0, 33}, 10, "11.0.33+0.0.10"},
		{[]int{11, 0, 33, 1}, 1, "11.0.33+1.0.1"},
		{[]int{21, 0, 13, 0, 3}, 2, "21.0.13+0.3.2"},
	} {
		if got := azulVersion(extractAzulVersion(tc.javaVersion), tc.javaVersion, tc.build); got != tc.want {
			t.Errorf("azulVersion(%v, %d) = %q, want %q", tc.javaVersion, tc.build, got, tc.want)
		}
	}
}

func TestUnitParseTarget(t *testing.T) {
	for _, tc := range []struct {
		target   string
		wantOS   string
		wantArch string
		wantErr  bool
	}{
		{target: "linux-amd64", wantOS: "linux", wantArch: "amd64"},
		{target: "linux-arm64", wantOS: "linux", wantArch: "arm64"},
		{target: "linux-ppc64le", wantOS: "linux", wantArch: "ppc64le"},
		{target: "linux-ppc", wantErr: true},
		{target: "linux-riscv", wantErr: true},
		{target: "", wantErr: true},
	} {
		t.Run(tc.target, func(t *testing.T) {
			os, arch, err := parseTarget(tc.target)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseTarget(%q) expected an error, got %q/%q", tc.target, os, arch)
				}
				return
			}

			if err != nil {
				t.Fatalf("parseTarget(%q) unexpected error: %v", tc.target, err)
			}
			if os != tc.wantOS || arch != tc.wantArch {
				t.Errorf("parseTarget(%q) = %q/%q, want %q/%q", tc.target, os, arch, tc.wantOS, tc.wantArch)
			}
		})
	}
}

func TestUnitDependencyFromExisting(t *testing.T) {
	existing := &cargo.ConfigMetadataDependency{
		ID:             "jdk-test",
		Name:           "Test JDK",
		Version:        "21.0.13",
		URI:            "https://example.com/jdk.tgz",
		Checksum:       "abc123",
		Source:         "https://example.com/src.tgz",
		SourceChecksum: "def456",
		Stacks:         []string{"*"},
		CPEs:           []string{"cpe-notation"},
		PURL:           "some-purl",
	}

	dep := dependencyFromExisting(existing, "21.0.13+1", "linux", "amd64")

	if dep.SHA256 != "abc123" {
		t.Errorf("checksum = %q, want %q", dep.SHA256, "abc123")
	}
	if dep.SourceSHA256 != "def456" {
		t.Errorf("source checksum = %q, want %q", dep.SourceSHA256, "def456")
	}
	if dep.Version != "21.0.13+1" {
		t.Errorf("version = %q, want %q", dep.Version, "21.0.13+1")
	}
	if dep.Target != "linux-amd64" {
		t.Errorf("target = %q, want %q", dep.Target, "linux-amd64")
	}
	if !slices.Equal(dep.CPEs, []string{"cpe-notation"}) {
		t.Errorf("cpes = %q, want %q", dep.CPEs, []string{"cpe-notation"})
	}
}

// libpak only reads the cpes key, so the metadata must not use the deprecated cpe one.
func TestUnitConvertToOutputFormatWritesCPEs(t *testing.T) {
	output, err := convertToOutputFormat([]Dependency{{
		ConfigMetadataDependency: cargo.ConfigMetadataDependency{ID: "jdk-test", CPEs: []string{"cpe-notation"}},
		Target:                   "linux-amd64",
	}})
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"cpes":["cpe-notation"]`) {
		t.Errorf("metadata = %s, want a cpes key", encoded)
	}
}

func TestUnitFindAdoptiumBinary(t *testing.T) {
	binaries := []AdoptiumBinary{
		{ImageType: "jre", OS: "linux", Architecture: "x64"},
		{ImageType: "staticlibs", OS: "linux", Architecture: "x64"},
		{ImageType: "jdk", OS: "linux", Architecture: "x64"},
		{ImageType: "jdk", OS: "mac", Architecture: "x64"},
	}

	binary, ok := findAdoptiumBinary(binaries, "jdk", "linux", "x64")
	if !ok {
		t.Fatal("expected to find a jdk/linux/x64 binary")
	}
	if binary.ImageType != "jdk" || binary.OS != "linux" {
		t.Errorf("findAdoptiumBinary returned the wrong binary: %+v", binary)
	}

	if _, ok := findAdoptiumBinary(binaries, "jdk", "linux", "aarch64"); ok {
		t.Error("expected no match for jdk/linux/aarch64")
	}
}

func assertValidSemver(t *testing.T, version string) {
	t.Helper()

	v, err := semver.NewVersion(version)
	if err != nil {
		t.Fatalf("%q is not valid semver: %v", version, err)
	}

	constraint, err := semver.NewConstraint(fmt.Sprintf("^%d", v.Major()))
	if err != nil {
		t.Fatalf("unable to build constraint for %q: %v", version, err)
	}
	if !constraint.Check(v) {
		t.Errorf("%q does not satisfy its major constraint ^%d", version, v.Major())
	}
}
