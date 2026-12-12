/*
 * Copyright 2018-2022 the original author or authors.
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
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sclevine/spec"

	jvmvendors "github.com/paketo-buildpacks/jvm-vendors"
)

func testNewManifest(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect

		path string
	)

	it.Before(func() {
		path = t.TempDir()
	})

	it.After(func() {
		Expect(os.RemoveAll(path)).To(Succeed())
	})

	it("returns empty manifest if file doesn't exist", func() {
		m, err := jvmvendors.NewManifest(path)
		Expect(err).NotTo(HaveOccurred())

		Expect(m.Len()).To(Equal(0))
	})

	it("returns populated manifest if file exists", func() {
		Expect(os.MkdirAll(filepath.Join(path, "META-INF"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "META-INF", "MANIFEST.MF"), []byte("test-key=test-value"), 0600)).To(Succeed())

		m, err := jvmvendors.NewManifest(path)
		Expect(err).NotTo(HaveOccurred())

		k, ok := m.Get("test-key")
		Expect(ok).To(BeTrue())
		Expect(k).To(Equal("test-value"))
	})

	it("returns proper values when lines are broken", func() {
		Expect(os.MkdirAll(filepath.Join(path, "META-INF"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "META-INF", "MANIFEST.MF"), []byte(`
Manifest-Version: 1.0
Implementation-Title: petclinic
Implementation-Version: 2.1.0.BUILD-SNAPSHOT
Start-Class: org.springframework.samples.petclinic.PetClinicApplicatio
 n
Spring-Boot-Classes: BOOT-INF/classes/
Spring-Boot-Lib: BOOT-INF/lib/
Build-Jdk-Spec: 1.8
Spring-Boot-Version: 2.1.6.RELEASE
Created-By: Maven Archiver 3.4.0
Main-Class: org.springframework.boot.loader.JarLauncher
`), 0600)).To(Succeed())
		m, err := jvmvendors.NewManifest(path)
		Expect(err).NotTo(HaveOccurred())

		k, ok := m.Get("Start-Class")
		Expect(ok).To(BeTrue())
		Expect(k).To(Equal("org.springframework.samples.petclinic.PetClinicApplication"))
	})

	it("keeps an unbalanced ${ in a header value", func() {
		Expect(os.MkdirAll(filepath.Join(path, "META-INF"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "META-INF", "MANIFEST.MF"), []byte(`Manifest-Version: 1.0
Build-Jdk-Spec: 17
Bundle-Description: costs ${100
`), 0600)).To(Succeed())

		m, err := jvmvendors.NewManifest(path)
		Expect(err).NotTo(HaveOccurred())

		k, ok := m.Get("Bundle-Description")
		Expect(ok).To(BeTrue())
		Expect(k).To(Equal("costs ${100"))
	})

	it("does not expand a balanced ${...} in a header value", func() {
		Expect(os.MkdirAll(filepath.Join(path, "META-INF"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "META-INF", "MANIFEST.MF"), []byte(`Manifest-Version: 1.0
Main-Class: org.example.Main
Implementation-Title: ${Main-Class}
Implementation-Version: ${project.version}
`), 0600)).To(Succeed())

		m, err := jvmvendors.NewManifest(path)
		Expect(err).NotTo(HaveOccurred())

		k, ok := m.Get("Implementation-Title")
		Expect(ok).To(BeTrue())
		Expect(k).To(Equal("${Main-Class}"))

		k, ok = m.Get("Implementation-Version")
		Expect(ok).To(BeTrue())
		Expect(k).To(Equal("${project.version}"))
	})
}

func testNewManifestFromJAR(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect
		path   string

		createJARFile = func(fileName string, mainClass string) string {
			fullPath := filepath.Join(path, fileName)

			archive, err := os.Create(fullPath)
			Expect(err).NotTo(HaveOccurred())
			defer func() { _ = archive.Close() }()
			zipWriter := zip.NewWriter(archive)

			if mainClass != "" {
				manifestWriter, err := zipWriter.Create("META-INF/MANIFEST.MF")
				Expect(err).NotTo(HaveOccurred())
				_, err = fmt.Fprintf(manifestWriter, "Main-Class: %s", mainClass)
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(zipWriter.Close()).To(Succeed())

			return fullPath
		}
	)

	it.Before(func() {
		path = t.TempDir()
	})

	it.After(func() {
		Expect(os.RemoveAll(path)).To(Succeed())
	})

	it("returns empty manifest if the JAR file doesn't contain a MANIFEST", func() {
		filePath := createJARFile("test.jar", "")

		m, err := jvmvendors.NewManifestFromJAR(filePath)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Len()).To(Equal(0))
	})

	it("returns a filled manifest if the JAR file contains a MANIFEST", func() {
		filePath := createJARFile("test.jar", "test.Main")

		m, err := jvmvendors.NewManifestFromJAR(filePath)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Len()).To(Equal(1))
		mainClass, ok := m.Get("Main-Class")
		Expect(ok).To(BeTrue())
		Expect(mainClass).To(Equal("test.Main"))
	})
}
