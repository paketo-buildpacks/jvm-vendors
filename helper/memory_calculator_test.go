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

package helper_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	. "github.com/onsi/gomega"
	"github.com/sclevine/spec"

	"github.com/paketo-buildpacks/libpak/v2/log"

	"github.com/paketo-buildpacks/jvm-vendors/calc"
	"github.com/paketo-buildpacks/jvm-vendors/helper"
)

func testMemoryCalculator(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect

		applicationPath   string
		memoryLimitPathV1 string
		memoryLimitPathV2 string
		memoryInfoPath    string
		m                 helper.MemoryCalculator
	)

	it.Before(func() {
		var err error

		applicationPath = t.TempDir()

		limitV1, err := os.CreateTemp("", "memory-calculator-memory-limit-v1")
		Expect(err).NotTo(HaveOccurred())
		Expect(limitV1.Close()).To(Succeed())
		Expect(os.RemoveAll(limitV1.Name())).To(Succeed())
		memoryLimitPathV1 = limitV1.Name()

		limitV2, err := os.CreateTemp("", "memory-calculator-memory-limit-v2")
		Expect(err).NotTo(HaveOccurred())
		Expect(limitV2.Close()).To(Succeed())
		Expect(os.RemoveAll(limitV2.Name())).To(Succeed())
		memoryLimitPathV2 = limitV2.Name()

		info, err := os.CreateTemp("", "memory-calculator-memory-info")
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Close()).To(Succeed())
		Expect(os.RemoveAll(info.Name())).To(Succeed())
		memoryInfoPath = info.Name()

		m = helper.MemoryCalculator{
			MemoryLimitPathV1: memoryLimitPathV1,
			MemoryLimitPathV2: memoryLimitPathV2,
			MemoryInfoPath:    memoryInfoPath,
			Logger:            log.NewPaketoLogger(io.Discard),
		}
	})

	it.After(func() {
		Expect(os.RemoveAll(applicationPath)).To(Succeed())
		Expect(os.RemoveAll(memoryLimitPathV1)).To(Succeed())
		Expect(os.RemoveAll(memoryLimitPathV2)).To(Succeed())
	})

	it("returns error if $BPI_APPLICATION_PATH is not set", func() {
		_, err := m.Execute()

		Expect(err).To(MatchError("$BPI_APPLICATION_PATH must be set"))
	})

	context("$BPI_APPLICATION_PATH", func() {
		it.Before(func() {
			t.Setenv("BPI_APPLICATION_PATH", applicationPath)
		})

		it("returns error if $BPI_JVM_CLASS_COUNT is not set", func() {
			_, err := m.Execute()

			Expect(err).To(MatchError("$BPI_JVM_CLASS_COUNT must be set"))
		})

		context("$BPI_JVM_CLASS_COUNT", func() {
			it.Before(func() {
				t.Setenv("BPI_JVM_CLASS_COUNT", "100")
			})

			it("returns default options", func() {
				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			context("$BPL_JVM_CLASS_ADJUSTMENT", func() {
				context("set to a static number", func() {
					context("positive number", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_CLASS_ADJUSTMENT", "10")
						})

						it("adjusts by a static factor", func() {
							Expect(m.Execute()).To(Equal(map[string]string{
								"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522688K -XX:MaxMetaspaceSize=13887K -XX:ReservedCodeCacheSize=240M -Xss1M",
							}))
						})
					})

					context("negative number", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_CLASS_ADJUSTMENT", "-40")
						})

						it("adjusts by a static factor", func() {
							Expect(m.Execute()).To(Equal(map[string]string{
								"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522785K -XX:MaxMetaspaceSize=13790K -XX:ReservedCodeCacheSize=240M -Xss1M",
							}))
						})
					})
				})

				context("set to a percentage", func() {
					context("value above 100%", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_CLASS_ADJUSTMENT", "110%")
						})

						it("adjusts by a percentage", func() {
							Expect(m.Execute()).To(Equal(map[string]string{
								"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522688K -XX:MaxMetaspaceSize=13887K -XX:ReservedCodeCacheSize=240M -Xss1M",
							}))
						})
					})

					context("value between 0 and 100%", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_CLASS_ADJUSTMENT", "60%")
						})

						it("adjusts by a percentage", func() {
							Expect(m.Execute()).To(Equal(map[string]string{
								"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522785K -XX:MaxMetaspaceSize=13790K -XX:ReservedCodeCacheSize=240M -Xss1M",
							}))
						})
					})

					context("negative number", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_CLASS_ADJUSTMENT", "-40%")
						})

						it("fails", func() {
							_, err := m.Execute()
							Expect(err).To(HaveOccurred())
							Expect(err).To(MatchError(HavePrefix("unable to parse $BPL_JVM_CLASS_ADJUSTMENT %s as a percentage", "-40%")))
						})
					})
				})
			})

			context("$BPL_JVM_HEADROOM", func() {
				it.Before(func() {
					t.Setenv("BPL_JVM_HEADROOM", "10")
				})

				it("passes $BPL_JVM_HEADROOM to calculator", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx417848K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("$BPL_JVM_HEAD_ROOM", func() {
				it.Before(func() {
					t.Setenv("BPL_JVM_HEAD_ROOM", "10")
				})

				it("passes $BPL_JVM_HEAD_ROOM to calculator", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx417848K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("$BPL_JVM_HEADROOM and $BPL_JVM_HEAD_ROOM", func() {
				it.Before(func() {
					t.Setenv("BPL_JVM_HEADROOM", "20")
					t.Setenv("BPL_JVM_HEAD_ROOM", "10")
				})

				it("passes $BPL_JVM_HEAD_ROOM to calculator", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx417848K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("$BPL_JVM_LOADED_CLASS_COUNT", func() {
				it.Before(func() {
					t.Setenv("BPL_JVM_LOADED_CLASS_COUNT", "100")
				})

				it("passes $BPL_JVM_LOADED_CLASS_COUNT to calculator", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522337K -XX:MaxMetaspaceSize=14238K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("$BPL_JVM_THREAD_COUNT", func() {
				it.Before(func() {
					t.Setenv("BPL_JVM_THREAD_COUNT", "100")
				})

				it("passes $BPL_JVM_THREAD_COUNT to calculator", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx676305K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			it("limits total memory to all available memory if no memory limit set", func() {
				const s = `
					MemTotal:       16400152 kB
					MemFree:        10477724 kB
					MemAvailable:   11514136 kB
					Buffers:          112396 kB
				`

				Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, helper.UnsetTotalMemory, 10), 0600)).To(Succeed())
				Expect(os.WriteFile(memoryInfoPath, []byte(s), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx10988265K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			it("limits total memory to 1G if unable to get amount of available memory", func() {
				const s = `
					MemTotal:       16400152 kB
					MemFree:        10477724 kB
					MemAvailable:   WILL NOT PARSE
					Buffers:          112396 kB
				`

				Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, helper.UnsetTotalMemory, 10), 0600)).To(Succeed())
				Expect(os.WriteFile(memoryInfoPath, []byte(s), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			it("limits total memory to 1G if unable to determine total memory", func() {
				Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, helper.UnsetTotalMemory, 10), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			it("limits total memory to 64T", func() {
				Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, helper.MaxJVMSize+1, 10), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx68718950865K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			it("limits total memory to container size if set", func() {
				Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 10*calc.Gibi, 10), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx9959889K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			context("low-profile mode (container < 1G)", func() {
				context("BPL_LOW_MEMORY_PROFILE_DISABLED=true", func() {
					it.Before(func() {
						t.Setenv("BPL_LOW_MEMORY_PROFILE_DISABLED", "true")
					})

					it("keeps the standard settings and does not log the profile", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

						var logOutput strings.Builder
						m.Logger = log.NewPaketoLogger(&logOutput)

						// Unscaled defaults (240M code cache + 250 * 1M stack) exceed 512M.
						_, err := m.Execute()
						Expect(err).To(HaveOccurred())
						Expect(err.Error()).To(ContainSubstring("fixed memory regions require"))
						Expect(logOutput.String()).NotTo(ContainSubstring("low memory profile"))
					})
				})

				context("BPL_LOW_MEMORY_PROFILE_DISABLED is not a boolean", func() {
					it.Before(func() {
						t.Setenv("BPL_LOW_MEMORY_PROFILE_DISABLED", "maybe")
					})

					it("returns an error", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

						_, err := m.Execute()
						Expect(err).To(MatchError(ContainSubstring("unable to convert $BPL_LOW_MEMORY_PROFILE_DISABLED=maybe to boolean")))
					})
				})

				context("BPL_LOW_MEMORY_PROFILE_DISABLED=false", func() {
					it.Before(func() {
						t.Setenv("BPL_LOW_MEMORY_PROFILE_DISABLED", "false")
					})

					it("applies the low memory profile", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

						result, err := m.Execute()
						Expect(err).NotTo(HaveOccurred())
						Expect(result["JAVA_TOOL_OPTIONS"]).To(ContainSubstring("-Xss512K"))
					})
				})

				context("by default", func() {
					it("logs that the low memory profile is applied", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

						var logOutput strings.Builder
						m.Logger = log.NewPaketoLogger(&logOutput)

						_, err := m.Execute()
						Expect(err).NotTo(HaveOccurred())
						Expect(logOutput.String()).To(ContainSubstring("Container memory is below 1G, applying the low memory profile"))
						Expect(logOutput.String()).NotTo(ContainSubstring("WARNING: Container memory is below 1G"))
					})

					it("does not apply the profile at 1G", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, calc.Gibi, 10), 0600)).To(Succeed())

						var logOutput strings.Builder
						m.Logger = log.NewPaketoLogger(&logOutput)

						result, err := m.Execute()
						Expect(err).NotTo(HaveOccurred())
						Expect(result["JAVA_TOOL_OPTIONS"]).To(ContainSubstring("-Xss1M"))
						Expect(logOutput.String()).NotTo(ContainSubstring("low memory profile"))
					})

					it("scales stack, threads, and code cache at 512M", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

						result, err := m.Execute()
						Expect(err).NotTo(HaveOccurred())
						opts := result["JAVA_TOOL_OPTIONS"]
						Expect(opts).To(ContainSubstring("-Xss512K"))
						Expect(opts).To(ContainSubstring("-XX:ReservedCodeCacheSize=120M"))
						Expect(opts).NotTo(ContainSubstring("-Xss1M"))
						Expect(opts).NotTo(ContainSubstring("-XX:ReservedCodeCacheSize=240M"))
					})

					it("scales stack, threads, and code cache at 256M", func() {
						Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 256*calc.Mebi, 10), 0600)).To(Succeed())

						result, err := m.Execute()
						Expect(err).NotTo(HaveOccurred())
						opts := result["JAVA_TOOL_OPTIONS"]
						Expect(opts).To(ContainSubstring("-Xss256K"))
						Expect(opts).To(ContainSubstring("-XX:ReservedCodeCacheSize=60M"))
						Expect(opts).NotTo(ContainSubstring("-Xss1M"))
						Expect(opts).NotTo(ContainSubstring("-XX:ReservedCodeCacheSize=240M"))
					})

					context("$BPL_JVM_THREAD_COUNT set with 256M container", func() {
						it.Before(func() {
							t.Setenv("BPL_JVM_THREAD_COUNT", "50")
						})

						it("respects user thread count, still scales stack and code cache", func() {
							Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 256*calc.Mebi, 10), 0600)).To(Succeed())

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							opts := result["JAVA_TOOL_OPTIONS"]
							Expect(opts).To(ContainSubstring("-Xss256K"))
							Expect(opts).To(ContainSubstring("-XX:ReservedCodeCacheSize=60M"))
						})
					})

					context("user sets -XX:ReservedCodeCacheSize in $JAVA_TOOL_OPTIONS with 256M container", func() {
						it.Before(func() {
							t.Setenv("JAVA_TOOL_OPTIONS", "-XX:ReservedCodeCacheSize=120M")
						})

						it("respects user code cache, still scales stack", func() {
							Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 256*calc.Mebi, 10), 0600)).To(Succeed())

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							opts := result["JAVA_TOOL_OPTIONS"]
							Expect(opts).To(ContainSubstring("-Xss256K"))
							Expect(opts).To(ContainSubstring("-XX:ReservedCodeCacheSize=120M"))
						})
					})

					context("user sets -Xmx in $JAVA_TOOL_OPTIONS", func() {
						it.Before(func() {
							t.Setenv("JAVA_TOOL_OPTIONS", "-Xmx200M")
						})

						it("emits a warning about -Xmx", func() {
							var logOutput strings.Builder
							m.Logger = log.NewPaketoLogger(&logOutput)

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							Expect(logOutput.String()).To(ContainSubstring("WARNING: -Xmx is set directly in $JAVA_TOOL_OPTIONS"))
							_ = result
						})
					})

					context("compact object headers with Java 25+", func() {
						it.Before(func() {
							t.Setenv("BPI_JVM_VERSION", "25.0.0")
						})

						it("appends -XX:+UseCompactObjectHeaders for Java 25+", func() {
							Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							opts := result["JAVA_TOOL_OPTIONS"]
							Expect(opts).To(ContainSubstring("-XX:+UseCompactObjectHeaders"))
						})
					})

					context("compact object headers with Java 24", func() {
						it.Before(func() {
							t.Setenv("BPI_JVM_VERSION", "24.0.0")
						})

						it("does not append -XX:+UseCompactObjectHeaders for Java < 25", func() {
							Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							opts := result["JAVA_TOOL_OPTIONS"]
							Expect(opts).NotTo(ContainSubstring("-XX:+UseCompactObjectHeaders"))
						})
					})

					context("compact object headers without BPI_JVM_VERSION", func() {
						it("does not append -XX:+UseCompactObjectHeaders when version is not set", func() {
							Expect(os.WriteFile(memoryLimitPathV1, strconv.AppendInt([]byte{}, 512*calc.Mebi, 10), 0600)).To(Succeed())

							result, err := m.Execute()
							Expect(err).NotTo(HaveOccurred())
							opts := result["JAVA_TOOL_OPTIONS"]
							Expect(opts).NotTo(ContainSubstring("-XX:+UseCompactObjectHeaders"))
						})
					})
				})
			})

			it("limits total memory to container size if V2 set", func() {
				Expect(os.WriteFile(memoryLimitPathV2, strconv.AppendInt([]byte{}, 11*calc.Gibi, 10), 0600)).To(Succeed())

				Expect(m.Execute()).To(Equal(map[string]string{
					"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx11008465K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
				}))
			})

			context("$JAVA_TOOL_OPTIONS", func() {
				it.Before(func() {
					t.Setenv("JAVA_TOOL_OPTIONS", "test-java-tool-options")
				})

				it("returns default options appended to existing $JAVA_TOOL_OPTIONS", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "test-java-tool-options -XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("$JAVA_TOOL_OPTIONS with agents", func() {
				it.Before(func() {
					t.Setenv("JAVA_TOOL_OPTIONS", fmt.Sprintf("-javaagent:%s", filepath.Join("../count/testdata", "stub-dependency.jar")))
				})

				it("counts classes of agent jars supplied via $JAVA_TOOL_OPTIONS", func() {
					c, err := m.CountAgentClasses(os.Getenv("JAVA_TOOL_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": fmt.Sprintf("-javaagent:%s -XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M", filepath.Join("../count/testdata", "stub-dependency.jar")),
					}))
				})

				it("skips counting classes if agent jar(s) supplied via $JAVA_TOOL_OPTIONS can't be found", func() {
					t.Setenv("JAVA_TOOL_OPTIONS", fmt.Sprintf("-javaagent:!abc -javaagent:%s", filepath.Join("../count/testdata", "stub-dependency.jar")))
					c, err := m.CountAgentClasses(os.Getenv("JAVA_TOOL_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": fmt.Sprintf("-javaagent:!abc -javaagent:%s -XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M", filepath.Join("../count/testdata", "stub-dependency.jar")),
					}))
				})

				it("skips counting agent classes if no agent jar(s) are supplied", func() {
					t.Setenv("JAVA_TOOL_OPTIONS", "")
					c, err := m.CountAgentClasses(os.Getenv("JAVA_TOOL_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(0))
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": " -XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})

				it("does not change Metaspace if it has been user configured", func() {
					t.Setenv("JAVA_TOOL_OPTIONS", fmt.Sprintf("-XX:MaxMetaspaceSize=20000K -javaagent:%s", filepath.Join("../count/testdata", "stub-dependency.jar")))
					c, err := m.CountAgentClasses(os.Getenv("JAVA_TOOL_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxMetaspaceSize=20000K -javaagent:../count/testdata/stub-dependency.jar -XX:MaxDirectMemorySize=10M -Xmx516576K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("user configured", func() {
				it.Before(func() {
					t.Setenv("JAVA_TOOL_OPTIONS", "-XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M")
				})

				it("returns default options appended to existing $JAVA_TOOL_OPTIONS", func() {
					Expect(m.Execute()).To(Equal(map[string]string{
						"JAVA_TOOL_OPTIONS": "-XX:MaxDirectMemorySize=10M -Xmx522705K -XX:MaxMetaspaceSize=13870K -XX:ReservedCodeCacheSize=240M -Xss1M",
					}))
				})
			})

			context("classpath entries affect memory calculation", func() {
				// End-to-end tests exercising Execute() with real JAR files on the classpath.
				// These verify that libraries placed on the JVM classpath are included in the
				// loaded-class count used by the metaspace formula:
				//   metaspaceBytes = 14_000_000 + 5_800 * int(totalClasses * 0.35)
				//
				// The classpath JARs are Tomcat libraries downloaded from Maven Central — they model a
				// multi-JAR classpath but do not simulate any specific application topology or
				// classloader hierarchy.

				var (
					memLimitV2   string
					appDir       string
					thirdPartyCp string // shared classpath entries, reused across all It blocks
				)

				it.Before(func() {
					var err error
					// Each It() must clear env state inherited from sibling It()/Before hooks.
					for _, k := range []string{"CLASSPATH", "SECURITY_PROVIDERS_CLASSPATH", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS"} {
						Expect(os.Unsetenv(k)).To(Succeed())
					}

					appDir = t.TempDir()
					// Put a minimal class file in application path so count.Classes sees 2 classes.
					b, err := os.ReadFile(filepath.Join("../count/testdata", "stub-dependency.jar"))
					Expect(err).NotTo(HaveOccurred())
					Expect(os.WriteFile(filepath.Join(appDir, "app.jar"), b, 0644)).To(Succeed())

					f, err := os.CreateTemp("", "memlimit-v2")
					Expect(err).NotTo(HaveOccurred())
					fileName := f.Name()
					Expect(f.Close()).To(Succeed())
					Expect(os.RemoveAll(fileName)).To(Succeed())
					memLimitV2 = fileName

					// Pre-build the third-party classpath string reused across all It blocks
					cpJars := []string{
						mavenCentralJar(t, "org/apache/tomcat/tomcat-catalina/10.1.34/tomcat-catalina-10.1.34.jar"),
						mavenCentralJar(t, "org/apache/tomcat/tomcat-jasper/10.1.34/tomcat-jasper-10.1.34.jar"),
						mavenCentralJar(t, "org/apache/tomcat/tomcat-coyote/10.1.34/tomcat-coyote-10.1.34.jar"),
						mavenCentralJar(t, "org/apache/tomcat/tomcat-util/10.1.34/tomcat-util-10.1.34.jar"),
					}
					thirdPartyCp = strings.Join(cpJars, string(os.PathListSeparator))
				})

				it.After(func() {
					for _, k := range []string{"CLASSPATH", "SECURITY_PROVIDERS_CLASSPATH", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS"} {
						Expect(os.Unsetenv(k)).To(Succeed())
					}
					Expect(os.Remove(memLimitV2)).To(Succeed())
				})

				// --- Scenario 1: baseline (no classpath entries) ---
				// A 1 GiB container with 20,000 JVM classes and the stub application.
				it("baseline MetaspaceSize / Xmx with no classpath entries", func() {
					t.Setenv("BPI_JVM_CLASS_COUNT", "20000")
					Expect(os.WriteFile(memLimitV2, []byte(strconv.FormatInt(1*calc.Gibi, 10)), 0600)).To(Succeed())
					m.MemoryLimitPathV2 = memLimitV2

					result, err := m.Execute()
					Expect(err).NotTo(HaveOccurred())
					opts := result["JAVA_TOOL_OPTIONS"]

					// No external classpath → loadedClassCount = int((20000 + 2) * 0.35) = 7000
					// metaspaceBytes = 14_000_000 + 5_800 * 7_000 = 54_600_000 ≈ 53_320K
					// With 0% headroom and no other flags, direct=10M, stack=250*1M, codeCache=240M
					meta := extractMetaspaceK(t, opts)
					Expect(meta).To(Equal(int64(53320)))
				})

				// --- Scenario 2: third-party JARs on classpath ---
				// Four Tomcat JARs added to CLASSPATH.
				it("MetaspaceSize grows, Xmx shrinks when third-party JARs arrive on CLASSPATH", func() {
					t.Setenv("BPI_JVM_CLASS_COUNT", "20000")
					Expect(os.WriteFile(memLimitV2, []byte(strconv.FormatInt(1*calc.Gibi, 10)), 0600)).To(Succeed())
					m.MemoryLimitPathV2 = memLimitV2

					t.Setenv("CLASSPATH", thirdPartyCp)

					result, err := m.Execute()
					Expect(err).NotTo(HaveOccurred())
					classpathOpts := result["JAVA_TOOL_OPTIONS"]
					Expect(classpathOpts).To(ContainSubstring("-XX:MaxMetaspaceSize="))
					Expect(classpathOpts).To(ContainSubstring("-Xmx"))

					// Same config as Scenario 1, so metaspace matches exactly
					baselineMeta := int64(53320)
					cpMeta := extractMetaspaceK(t, classpathOpts)

					// every classpath class adds 0.35 loaded classes, i.e. 2030 bytes of metaspace
					Expect(cpMeta).To(BeNumerically(">", baselineMeta))

					// With fixed total memory, larger metaspace means smaller heap
					cpHeap := extractHeapK(t, classpathOpts)
					Expect(cpHeap).To(BeNumerically("<", 522705), // Known baseline heap for 1G/20000-classes config
						"heap must shrink when metaspace grows: %d < %d", cpHeap, 522705)
				})

				// --- Scenario 3: -cp flag in JDK_JAVA_OPTIONS ---
				// Same as Scenario 2 but classpath arrives via `-cp` rather than CLASSPATH env var.
				it("classpath supplied via `-cp` flag produces same metaspace increase", func() {
					t.Setenv("BPI_JVM_CLASS_COUNT", "20000")
					Expect(os.WriteFile(memLimitV2, []byte(strconv.FormatInt(1*calc.Gibi, 10)), 0600)).To(Succeed())
					m.MemoryLimitPathV2 = memLimitV2

					t.Setenv("JDK_JAVA_OPTIONS", fmt.Sprintf("-cp %s", thirdPartyCp))
					Expect(os.Unsetenv("CLASSPATH")).To(Succeed())

					result, err := m.Execute()
					Expect(err).NotTo(HaveOccurred())
					opts := result["JAVA_TOOL_OPTIONS"]
					Expect(opts).To(ContainSubstring("-XX:MaxMetaspaceSize="))

					cpMeta := extractMetaspaceK(t, opts)
					Expect(cpMeta).To(BeNumerically(">", int64(53320))) // baseline
				})

				// --- Scenario 4: agent + classpath de-duplication ---
				// An agent JAR that also appears on the classpath should be counted only once.
				it("agent jar on classpath is not double-counted", func() {
					t.Setenv("BPI_JVM_CLASS_COUNT", "20000")
					Expect(os.WriteFile(memLimitV2, []byte(strconv.FormatInt(1*calc.Gibi, 10)), 0600)).To(Succeed())
					m.MemoryLimitPathV2 = memLimitV2

					// Use an absolute agent path so normalization produces identical strings
					testDataDir, _ := os.Getwd()
					agentJarAbs := filepath.Join(testDataDir, "../count/testdata/stub-dependency.jar")

					// Step 1: agent jar redundantly listed on classpath alongside third-party JARs
					cpJars := append([]string{agentJarAbs}, strings.Split(thirdPartyCp, string(os.PathListSeparator))...)
					t.Setenv("CLASSPATH", strings.Join(cpJars, string(os.PathListSeparator)))
					t.Setenv("JAVA_TOOL_OPTIONS", "-javaagent:"+agentJarAbs)

					agentsOnly, err := m.Execute()
					Expect(err).NotTo(HaveOccurred())

					// Step 2: same classpath but without the agent jar — metaspace must stay identical
					// because deduplication should prevent the agent from being counted twice in step 1.
					t.Setenv("CLASSPATH", thirdPartyCp)
					t.Setenv("JAVA_TOOL_OPTIONS", "-javaagent:"+agentJarAbs)

					result, err := m.Execute()
					Expect(err).NotTo(HaveOccurred())

					metaWithAgentCp := extractMetaspaceK(t, agentsOnly["JAVA_TOOL_OPTIONS"])
					metaWithoutAgentCp := extractMetaspaceK(t, result["JAVA_TOOL_OPTIONS"])
					Expect(metaWithAgentCp).To(Equal(metaWithoutAgentCp),
						"the agent JAR is reachable twice but must contribute only once to metaspace")
				})
			})

			context("$CLASSPATH environment variable", func() {
				it.Before(func() {
					t.Setenv("CLASSPATH", "../count/testdata/stub-dependency.jar")
				})

				it("counts classes from JARs on the classpath", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})

			context("$CLASSPATH with agent jar also on classpath", func() {
				it.Before(func() {
					agentJar := "../count/testdata/stub-dependency.jar"
					t.Setenv("CLASSPATH", agentJar)
					t.Setenv("JAVA_TOOL_OPTIONS", fmt.Sprintf("-javaagent:%s", agentJar))
				})

				it("does not double-count an agent jar that is also on the classpath", func() {
					// CountAgentClasses reports classes counted by the agent
					agentCount, err := m.CountAgentClasses(os.Getenv("JAVA_TOOL_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(agentCount).To(Equal(2))

					// When the agent JAR path is included in the counted list,
					// ClasspathEntries filters it out, yielding zero additional classes.
					agentPaths, _ := helper.AgentPaths(os.Getenv("JAVA_TOOL_OPTIONS"))
					classpathCount, err := m.CountClasspathClasses(append([]string{applicationPath}, agentPaths...), os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(classpathCount).To(Equal(0))
				})
			})

			context("classpath option in $JDK_JAVA_OPTIONS", func() {
				it.Before(func() {
					t.Setenv("JDK_JAVA_OPTIONS", "-cp ../count/testdata/stub-dependency.jar")
				})

				it("counts classes from -cp argument", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})

			context("unparsable $JDK_JAVA_OPTIONS", func() {
				it("warns instead of failing the launch", func() {
					var logOutput strings.Builder
					m.Logger = log.NewPaketoLogger(&logOutput)

					c, err := m.CountClasspathClasses([]string{applicationPath}, `-Dgreeting="hello`)
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(0))
					Expect(logOutput.String()).To(ContainSubstring("WARNING: unable to determine the classpath entries"))
				})
			})

			context("classpath option with = syntax", func() {
				it.Before(func() {
					t.Setenv("JDK_JAVA_OPTIONS", "--class-path=../count/testdata/stub-dependency.jar")
				})

				it("counts classes from --class-path= argument", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})

			context("case insensitive classpath options", func() {
				it.Before(func() {
					t.Setenv("JDK_JAVA_OPTIONS", "-CP ../count/testdata/stub-dependency.jar")
				})

				it("matches -CP case insensitively", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})

			context("wildcard on classpath", func() {
				it.Before(func() {
					// Copy the stub JAR into a temp dir
					data, err := os.ReadFile("../count/testdata/stub-dependency.jar")
					Expect(err).NotTo(HaveOccurred())
					tmpDir := t.TempDir()
					jarPath := filepath.Join(tmpDir, "lib", "mylib.jar")
					Expect(os.MkdirAll(filepath.Dir(jarPath), 0755)).To(Succeed())
					Expect(os.WriteFile(jarPath, data, 0600)).To(Succeed())
					t.Setenv("CLASSPATH", filepath.Join(tmpDir, "lib", "*"))
				})

				it("expands wildcard entries to matching JARs", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})

			context("symlinked path on classpath", func() {
				it("resolves symlinks to avoid duplicate counting", func() {
					tmpDir := t.TempDir()
					libDir := filepath.Join(tmpDir, "real-lib")
					linkDir := filepath.Join(tmpDir, "link-lib")
					data, err := os.ReadFile("../count/testdata/stub-dependency.jar")
					Expect(err).NotTo(HaveOccurred())
					Expect(os.MkdirAll(libDir, 0755)).To(Succeed())
					Expect(os.WriteFile(filepath.Join(libDir, "stub.jar"), data, 0600)).To(Succeed())
					Expect(os.Symlink(libDir, linkDir)).To(Succeed())

					t.Setenv("CLASSPATH", filepath.Join(linkDir, "stub.jar"))
					// When the counted path (resolved via EvalSymlinks) matches the symlinked classpath entry,
					// the classpath entry is filtered out as already counted.
					counted := []string{libDir}
					c, err := m.CountClasspathClasses(counted, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(0))
				})
			})

			context("security providers classpath", func() {
				it.Before(func() {
					t.Setenv("SECURITY_PROVIDERS_CLASSPATH", "../count/testdata/stub-dependency.jar")
				})

				it("counts classes from SECURITY_PROVIDERS_CLASSPATH", func() {
					c, err := m.CountClasspathClasses([]string{applicationPath}, os.Getenv("JDK_JAVA_OPTIONS"))
					Expect(err).NotTo(HaveOccurred())
					Expect(c).To(Equal(2))
				})
			})
		})
	})
}

func testClasspathEntries(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect
	)

	it("returns empty list when no sources provide entries", func() {
		entries, err := helper.ClasspathEntries(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(BeEmpty())
	})

	it("collects entries from $CLASSPATH", func() {
		t.Setenv("CLASSPATH", "/path/to/lib/my.jar:/path/to/other.jar")
		entries, err := helper.ClasspathEntries(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(ConsistOf(HaveSuffix("/path/to/lib/my.jar"), HaveSuffix("/path/to/other.jar")))
	})

	it("collects classpath options from JVM options", func() {
		t.Setenv("CLASSPATH", "")
		t.Setenv("JDK_JAVA_OPTIONS", "-cp /path/to/app.jar")
		entries, err := helper.ClasspathEntries(nil, os.Getenv("JDK_JAVA_OPTIONS"))
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
		Expect(entries[0]).To(HaveSuffix("/path/to/app.jar"))
	})

	it("filters counted locations", func() {
		tmpDir := t.TempDir()
		appJar := filepath.Join(tmpDir, "app.jar")
		Expect(os.WriteFile(appJar, []byte{}, 0600)).To(Succeed())

		t.Setenv("CLASSPATH", appJar+":"+filepath.Join(tmpDir, "lib", "ext.jar"))
		Expect(os.MkdirAll(filepath.Join(tmpDir, "lib"), 0755)).To(Succeed())
		entries, err := helper.ClasspathEntries([]string{appJar}, "", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(1))
		Expect(entries[0]).To(HaveSuffix(filepath.Join("lib", "ext.jar")))
	})

	it("skips nonexistent paths gracefully", func() {
		t.Setenv("CLASSPATH", "")
		// Nonexistent directories in $CLASSPATH are simply ignored (no error)
		t.Setenv("CLASSPATH", "/nonexistent/lib/my.jar:/also/nonexistent/lib/ext.jar")
		entries, err := helper.ClasspathEntries(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(2))
	})

	it("includes security providers classpath alongside classpath", func() {
		t.Setenv("CLASSPATH", "/first.jar")
		t.Setenv("SECURITY_PROVIDERS_CLASSPATH", "/provider.jar")
		entries, err := helper.ClasspathEntries(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(HaveLen(2))
	})
}

func testAgentPaths(t *testing.T, context spec.G, it spec.S) {
	var (
		Expect = NewWithT(t).Expect
	)

	it("extracts agent paths from javaagent options", func() {
		opts := "-javaagent:/path/to/agent.jar -Xdebug -javaagent:/another.jar"
		paths, err := helper.AgentPaths(opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(paths).To(HaveLen(2))
		Expect(paths[0]).To(Equal("/path/to/agent.jar"))
		Expect(paths[1]).To(Equal("/another.jar"))
	})

	it("handles empty options", func() {
		paths, err := helper.AgentPaths("")
		Expect(err).NotTo(HaveOccurred())
		Expect(paths).To(BeEmpty())
	})
}

// mavenCentralJar returns the path of a JAR downloaded from Maven Central, which is kept in the
// temporary directory of the machine so that it is downloaded only once.
func mavenCentralJar(t *testing.T, path string) string {
	t.Helper()

	dir := filepath.Join(os.TempDir(), "jvm-vendors-test-jars")
	file := filepath.Join(dir, filepath.Base(path))
	if _, err := os.Stat(file); err == nil {
		return file
	}

	resp, err := http.Get("https://repo1.maven.org/maven2/" + path)
	if err != nil {
		t.Fatalf("unable to download %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unable to download %s: %s", path, resp.Status)
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("unable to create %s: %v", dir, err)
	}
	// download to a temporary name, so that an interrupted download is never taken for the JAR
	tmp, err := os.CreateTemp(dir, "download-")
	if err != nil {
		t.Fatalf("unable to create file in %s: %v", dir, err)
	}
	_, err = io.Copy(tmp, resp.Body)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		t.Fatalf("unable to store %s: %v", file, err)
	}

	return file
}

// extractMetaspaceK extracts the numeric value (in K) from -XX:MaxMetaspaceSize=NK in a JAVA_TOOL_OPTIONS string.
func extractMetaspaceK(t *testing.T, opts string) int64 {
	t.Helper()
	_, after, ok := strings.Cut(opts, "-XX:MaxMetaspaceSize=")
	if !ok {
		t.Fatalf("expected -XX:MaxMetaspaceSize= in %q", opts)
	}
	kIdx := strings.Index(after, "K")
	if kIdx == -1 {
		t.Fatalf("expected K suffix in MaxMetaspaceSize=%q", after)
	}
	var val int64
	_, err := fmt.Sscanf(after[:kIdx], "%d", &val)
	if err != nil {
		t.Fatalf("failed to parse MaxMetaspaceSize value %q: %v", after[:kIdx], err)
	}
	return val
}

// extractHeapK extracts the numeric value (in K) from -XmxNK in a JAVA_TOOL_OPTIONS string.
func extractHeapK(t *testing.T, opts string) int64 {
	t.Helper()
	idx := strings.Index(opts, "-Xmx")
	if idx == -1 {
		t.Fatalf("expected -Xmx in %q", opts)
	}
	// Move past "Xmx" to get to the numeric value
	numStart := idx + 4 // len("-Xmx") = 4
	// Find the space or end of string that terminates the value
	sub := opts[numStart:]
	spaceIdx := strings.Index(sub, " ")
	if spaceIdx != -1 {
		sub = sub[:spaceIdx]
	}
	kIdx := strings.Index(sub, "K")
	if kIdx == -1 {
		t.Fatalf("expected K suffix in Xmx=%q", sub)
	}
	var val int64
	_, err := fmt.Sscanf(sub[:kIdx], "%d", &val)
	if err != nil {
		t.Fatalf("failed to parse Xmx value %q: %v", sub[:kIdx], err)
	}
	return val
}
