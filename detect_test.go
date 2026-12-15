/*
 * Copyright 2018-2025 the original author or authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *      https://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package jvmvendors_test

import (
	"testing"

	"github.com/buildpacks/libcnb/v2"
	. "github.com/onsi/gomega"
	"github.com/sclevine/spec"

	jvmvendors "github.com/paketo-buildpacks/jvm-vendors"
)

func testDetect(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect

		ctx libcnb.DetectContext
	)

	it("includes build plan options", func() {
		ctx.Buildpack.Metadata = map[string]any{
			"configurations": []map[string]any{
				{
					"name":    "BP_JVM_VENDORS",
					"default": "adopt-openjdk,corretto",
				},
				{
					"name":    "BP_JVM_VENDOR",
					"default": "adopt-openjdk",
				},
			},
		}

		Expect(jvmvendors.Detect(ctx)).To(Equal(libcnb.DetectResult{
			Pass: true,
			Plans: []libcnb.BuildPlan{
				{
					Provides: []libcnb.BuildPlanProvide{
						{Name: "jdk"},
						{Name: "native-image-builder"},
						{Name: "jre"},
						{Name: "jvm-other-vendor"},
					},
					Requires: []libcnb.BuildPlanRequire{
						{Name: "jdk"},
						{Name: "jvm-other-vendor"},
					},
				},
				{
					Provides: []libcnb.BuildPlanProvide{
						{Name: "jdk"},
						{Name: "native-image-builder"},
						{Name: "jvm-other-vendor"},
					},
					Requires: []libcnb.BuildPlanRequire{
						{Name: "jdk"},
						{Name: "jvm-other-vendor"},
					},
				},
				{
					Provides: []libcnb.BuildPlanProvide{
						{Name: "jdk"},
						{Name: "jre"},
						{Name: "jvm-other-vendor"},
					},
					Requires: []libcnb.BuildPlanRequire{{Name: "jvm-other-vendor"}},
				},
				{
					Provides: []libcnb.BuildPlanProvide{
						{Name: "jdk"},
						{Name: "jvm-other-vendor"},
					},
					Requires: []libcnb.BuildPlanRequire{{Name: "jvm-other-vendor"}},
				},
				{
					Provides: []libcnb.BuildPlanProvide{
						{Name: "jre"},
						{Name: "jvm-other-vendor"},
					},
					Requires: []libcnb.BuildPlanRequire{{Name: "jvm-other-vendor"}},
				},
			},
		}))
	})

	it("fails if vendors don't load", func() {
		ctx.Buildpack.Metadata = map[string]any{
			"configurations": []map[string]any{},
		}

		_, err := jvmvendors.Detect(ctx)
		Expect(err).To(HaveOccurred())
		Expect(err).To(MatchError("unable to load JVM vendors\nBP_JVM_VENDORS is empty"))
	})

	it("fails if the vendor is unknown", func() {
		ctx.Buildpack.Metadata = map[string]any{
			"configurations": []map[string]any{
				{
					"name":    "BP_JVM_VENDORS",
					"default": "adopt-openjdk,corretto",
				},
				{
					"name":    "BP_JVM_VENDOR",
					"default": "missing",
				},
			},
		}

		result, err := jvmvendors.Detect(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Pass).To(BeFalse())
	})

	it("passes only with another buildpack for the vendor, before or after", func() {
		ctx.Buildpack.Metadata = map[string]any{
			"configurations": []map[string]any{
				{
					"name":    "BP_JVM_VENDORS",
					"default": "adopt-openjdk,corretto",
				},
				{
					"name":    "BP_JVM_VENDOR",
					"default": "sap-machine",
				},
			},
		}

		result, err := jvmvendors.Detect(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(libcnb.DetectResult{
			Pass: true,
			Plans: []libcnb.BuildPlan{
				{Requires: []libcnb.BuildPlanRequire{{Name: "jre"}}},
				{Provides: []libcnb.BuildPlanProvide{{Name: "jvm-other-vendor"}}},
			},
		}))
	})
}
