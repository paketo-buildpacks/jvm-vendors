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

package jvmvendors

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/buildpacks/libcnb/v2"
	"github.com/paketo-buildpacks/libpak/v2"
	"github.com/paketo-buildpacks/libpak/v2/log"

	"github.com/paketo-buildpacks/jvm-vendors/internal"
)

const (
	PlanEntryNativeImageBuilder = "native-image-builder"
	PlanEntryJRE                = "jre"
	PlanEntryJDK                = "jdk"
	// PlanEntryOtherVendor is provided by a buildpack that lacks the requested vendor, and required by the one that has it.
	PlanEntryOtherVendor = "jvm-other-vendor"
)

func Detect(context libcnb.DetectContext) (libcnb.DetectResult, error) {
	logger := log.NewPaketoLogger(os.Stdout)

	md, err := libpak.NewBuildModuleMetadata(context.Buildpack.Metadata)
	if err != nil {
		return libcnb.DetectResult{}, fmt.Errorf("unable to create build module metadata\n%w", err)
	}

	cr, err := libpak.NewConfigurationResolver(md)
	if err != nil {
		return libcnb.DetectResult{}, fmt.Errorf("unable to create configuration resolver\n%w", err)
	}

	jvmVendors, err := internal.LoadJvmVendors(&cr)
	if err != nil {
		return libcnb.DetectResult{}, fmt.Errorf("unable to load JVM vendors\n%w", err)
	}

	jvmVendor, _ := cr.Resolve("BP_JVM_VENDOR")
	if jvmVendor != "" && !slices.Contains(jvmVendors, jvmVendor) {
		if !slices.Contains(internal.KnownVendors, jvmVendor) {
			logger.Bodyf("No JVM vendor with '%s' found, no JRE nor JDK is provided in the build resolution. Known vendors: %s",
				jvmVendor, strings.Join(internal.KnownVendors, ", "))
			return libcnb.DetectResult{Pass: false}, nil
		}
		// Pass only if a buildpack with this vendor is in the group: before this one (it provides the JRE) or after it.
		logger.Bodyf("JVM vendor '%s' is not in this buildpack, which carries %q. Another buildpack must provide it, or no JRE nor JDK is provided and detection fails",
			jvmVendor, jvmVendors)
		return libcnb.DetectResult{
			Pass: true,
			Plans: []libcnb.BuildPlan{
				{Requires: []libcnb.BuildPlanRequire{{Name: PlanEntryJRE}}},
				{Provides: []libcnb.BuildPlanProvide{{Name: PlanEntryOtherVendor}}},
			},
		}, nil
	}

	result := libcnb.DetectResult{
		Pass: true,
		Plans: []libcnb.BuildPlan{
			{
				Provides: []libcnb.BuildPlanProvide{
					{Name: PlanEntryJDK},
					{Name: PlanEntryNativeImageBuilder},
					{Name: PlanEntryJRE},
				},
				Requires: []libcnb.BuildPlanRequire{
					{Name: PlanEntryJDK},
				},
			},
			{
				Provides: []libcnb.BuildPlanProvide{
					{Name: PlanEntryJDK},
					{Name: PlanEntryNativeImageBuilder},
				},
				Requires: []libcnb.BuildPlanRequire{
					{Name: PlanEntryJDK},
				},
			},
			{
				Provides: []libcnb.BuildPlanProvide{
					{Name: PlanEntryJDK},
					{Name: PlanEntryJRE},
				},
			},
			{
				Provides: []libcnb.BuildPlanProvide{
					{Name: PlanEntryJDK},
				},
			},
			{
				Provides: []libcnb.BuildPlanProvide{
					{Name: PlanEntryJRE},
				},
			},
		},
	}
	// Lets buildpacks listed before this one, which lack the requested vendor, pass detection.
	for i := range result.Plans {
		result.Plans[i].Provides = append(result.Plans[i].Provides, libcnb.BuildPlanProvide{Name: PlanEntryOtherVendor})
		result.Plans[i].Requires = append(result.Plans[i].Requires, libcnb.BuildPlanRequire{Name: PlanEntryOtherVendor})
	}
	return result, nil
}
