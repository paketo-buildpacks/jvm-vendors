/*
 * Copyright 2018-2020 the original author or authors.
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

package count_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sclevine/spec"

	"github.com/paketo-buildpacks/jvm-vendors/count"
)

func testCountClasses(t *testing.T, context spec.G, it spec.S) {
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

	it("counts files on filesystem", func() {
		Expect(os.WriteFile(filepath.Join(path, "alpha.class"), []byte{}, 0600)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(path, "bravo"), 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(path, "bravo", "charlie.class"), []byte{}, 0600)).To(Succeed())

		Expect(count.Classes(path)).To(Equal(2))
	})

	it("counts files in single archive", func() {
		Expect(count.JarClasses("testdata/stub-dependency.jar")).To(Equal(2))
	})

	it("counts files with nested archives 1 level down", func() {
		Expect(count.Classes("testdata/nested")).To(Equal(4))
	})

	it("counts files including any nested 1 level down", func() {
		Expect(count.Classes("testdata")).To(Equal(6))
	})

	it("skips empty zip/jar files with none in the name", func() {
		Expect(os.WriteFile(filepath.Join(path, "test-none.jar"), []byte{}, 0600)).To(Succeed())

		Expect(count.Classes(path)).To(Equal(0))
	})

	it("skips directories with .jar suffix", func() {
		Expect(os.MkdirAll(filepath.Join(path, "bad-dir.jar"), 0755)).To(Succeed())

		Expect(count.Classes(path)).To(Equal(0))
	})

	it("skips bad jar files", func() {
		Expect(os.WriteFile(filepath.Join(path, "bad-jar.jar"), []byte{}, 0600)).To(Succeed())

		Expect(count.Classes(path)).To(Equal(0))
	})
}

func testJarExtensions(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect
	)

	it("recognizes lowercase .jar extension", func() {
		Expect(count.IsJar("dependency.jar")).To(BeTrue())
	})

	it("recognizes uppercase .JAR extension", func() {
		Expect(count.IsJar("dependency.JAR")).To(BeTrue())
	})

	it("rejects non-JAR names", func() {
		Expect(count.IsJar("archive.zip")).To(BeFalse())
		Expect(count.IsJar("file.class")).To(BeFalse())
		Expect(count.IsJar(".jar.bak")).To(BeFalse())
	})
}

func testCountClasspathJars(t *testing.T, context spec.G, it spec.S) {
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

	it("counts classes in a JAR with lowercase .jar extension found by wildcard", func() {
		jarPath := filepath.Join(path, "stub.jar")
		data, err := os.ReadFile(filepath.Join("testdata", "stub-dependency.jar"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(jarPath, data, 0600)).To(Succeed())

		c, err := count.JarClasses(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(Equal(2))
	})

	it("counts classes in a JAR with uppercase .JAR extension found by wildcard", func() {
		jarPath := filepath.Join(path, "stub.JAR")
		data, err := os.ReadFile(filepath.Join("testdata", "stub-dependency.jar"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(jarPath, data, 0600)).To(Succeed())

		c, err := count.JarClasses(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(Equal(2))
	})

	it("counts classes of both lowercase and uppercase JARs in same directory", func() {
		lowerPath := filepath.Join(path, "lower.jar")
		upperPath := filepath.Join(path, "upper.JAR")
		data, err := os.ReadFile(filepath.Join("testdata", "stub-dependency.jar"))
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(lowerPath, data, 0600)).To(Succeed())
		Expect(os.WriteFile(upperPath, data, 0600)).To(Succeed())

		c, err := count.JarClasses(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(Equal(4))
	})

	it("counts classes in a nested JAR with uppercase .JAR extension", func() {
		data, err := os.ReadFile(filepath.Join("testdata", "stub-dependency.jar"))
		Expect(err).NotTo(HaveOccurred())

		outer, err := os.Create(filepath.Join(path, "outer.jar"))
		Expect(err).NotTo(HaveOccurred())
		w := zip.NewWriter(outer)
		nested, err := w.Create("BOOT-INF/lib/nested.JAR")
		Expect(err).NotTo(HaveOccurred())
		_, err = nested.Write(data)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.Close()).To(Succeed())
		Expect(outer.Close()).To(Succeed())

		c, err := count.JarClasses(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(c).To(Equal(2))
	})
}
