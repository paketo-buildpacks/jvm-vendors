package internal

import (
	"fmt"
	"strings"

	"github.com/paketo-buildpacks/libpak/v2"
)

// KnownVendors are the vendors of the buildpacks built from this repository, see multi-implementation.json.
var KnownVendors = []string{
	"adoptium", "alibaba-dragonwell", "amazon-corretto", "azul-zulu", "bellsoft-liberica",
	"eclipse-openj9", "graalvm", "microsoft-openjdk", "oracle", "sap-machine",
}

func LoadJvmVendors(cr *libpak.ConfigurationResolver) ([]string, error) {
	jvmVendorsRaw, _ := cr.Resolve("BP_JVM_VENDORS")
	if jvmVendorsRaw == "" {
		return []string{}, fmt.Errorf("BP_JVM_VENDORS is empty")
	}

	jvmVendors := []string{}
	for _, jvmVendorDirty := range strings.Split(jvmVendorsRaw, ",") {
		jvmVendor := strings.TrimSpace(jvmVendorDirty)
		if jvmVendor != "" {
			jvmVendors = append(jvmVendors, jvmVendor)
		}
	}

	return jvmVendors, nil
}
