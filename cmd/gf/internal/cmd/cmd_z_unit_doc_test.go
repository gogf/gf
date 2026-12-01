// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/text/gstr"
	"github.com/gogf/gf/v2/util/guid"
)

func Test_Doc_ParseProjectDocVersion(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cases := []struct {
			input string
			want  string
			isErr bool
		}{
			{"v2.9.2", "2.9.x", false},
			{"2.10.6", "2.10.x", false},
			{" v1.16.3 ", "1.16.x", false},
			{"", "", true},
			{"invalid", "", true},
		}
		for _, item := range cases {
			version, err := parseProjectDocVersion(item.input)
			if item.isErr {
				t.AssertNE(err, nil)
				continue
			}
			t.AssertNil(err)
			t.Assert(version, item.want)
		}
	})
}

func Test_Doc_ParseGoFrameVersionFromGoMod(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := `module demo

go 1.20

require (
	github.com/gogf/gf/v2 v2.9.2
)
`
		version, err := parseGoFrameVersionFromGoMod(content)
		t.AssertNil(err)
		t.Assert(version, "v2.9.2")

		_, err = parseGoFrameVersionFromGoMod("module demo\n")
		t.AssertNE(err, nil)
	})
}

func Test_Doc_ResolveDocVersion(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		catalog := newDocCatalog(builtinDocEntries)
		cases := []struct {
			language       DocLanguage
			requested      string
			projectVersion string
			wantVersion    string
			wantNotice     bool
		}{
			{DocLanguageZH, DocVersionAuto, "v2.9.2", "2.9.x", false},
			{DocLanguageZH, DocVersionAuto, "v2.10.6", DocVersionLatestID, false},
			{DocLanguageZH, DocVersionAuto, "v3.0.0", DocVersionLatestID, true},
			{DocLanguageZH, DocVersionAuto, "", DocVersionLatestID, false},
			{DocLanguageEN, DocVersionAuto, "v2.8.1", DocVersionLatestID, true},
			{DocLanguageZH, "2.8.x", "", "2.8.x", false},
			{DocLanguageZH, DocVersionLatest, "", DocVersionLatestID, false},
		}
		for _, item := range cases {
			version, notice, err := resolveDocVersion(
				catalog, item.language, item.requested, item.projectVersion,
			)
			t.AssertNil(err)
			t.Assert(version, item.wantVersion)
			if item.wantNotice {
				t.AssertNE(notice, "")
			} else {
				t.Assert(notice, "")
			}
		}
	})
}

func Test_Doc_ResolveDocBranch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		catalog := newDocCatalog(builtinDocEntries)
		cases := []struct {
			language DocLanguage
			edition  DocEdition
			version  string
			want     string
			isErr    bool
		}{
			{DocLanguageZH, DocEditionLite, DocVersionLatestID, "gh-pages-lite-zh", false},
			{DocLanguageEN, DocEditionLite, "2.9.x", "gh-pages-lite-en-2.9.x", false},
			{DocLanguageBoth, DocEditionLite, DocVersionLatestID, "gh-pages-lite", false},
			{DocLanguageZH, DocEditionFull, "2.9.x", "gh-pages", false},
			{DocLanguageBoth, DocEditionLite, "2.9.x", "", true},
			{DocLanguageEN, DocEditionLite, "2.8.x", "", true},
			{DocLanguageZH, DocEditionLite, "9.9.x", "", true},
		}
		for _, item := range cases {
			branch, err := resolveDocBranch(catalog, item.language, item.edition, item.version)
			if item.isErr {
				t.AssertNE(err, nil)
				continue
			}
			t.AssertNil(err)
			t.Assert(branch, item.want)
		}
	})
}

func Test_Doc_ParseLanguageAndEdition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		language, err := parseDocLanguage("")
		t.AssertNil(err)
		t.Assert(language, DocLanguageZH)

		language, err = parseDocLanguage("EN")
		t.AssertNil(err)
		t.Assert(language, DocLanguageEN)

		_, err = parseDocLanguage("fr")
		t.AssertNE(err, nil)

		edition, err := parseDocEdition("")
		t.AssertNil(err)
		t.Assert(edition, DocEditionLite)

		edition, err = parseDocEdition("FULL")
		t.AssertNil(err)
		t.Assert(edition, DocEditionFull)

		_, err = parseDocEdition("mini")
		t.AssertNE(err, nil)
	})
}

func Test_Doc_CatalogVersions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		catalog := newDocCatalog(builtinDocEntries)
		t.Assert(len(catalog.versions(DocLanguageZH)), 12)
		t.Assert(len(catalog.versions(DocLanguageEN)), 2)
		t.Assert(len(catalog.versions(DocLanguageBoth)), 1)
	})
}

func Test_Doc_ParseDocBranches(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		branches := []string{
			"gh-pages-lite-zh-2.8.x",
			"gh-pages",
			"gh-pages-lite-zh-2.9.x",
			"gh-pages-lite-en-2.9.x",
			"gh-pages-lite-zh",
			"gh-pages-lite-en",
			"gh-pages-lite",
			"gh-pages-lite-zh-1.16.x",
			"unknown-branch",
		}
		catalog := newDocCatalog(parseDocBranches(branches))
		zhVersions := catalog.versions(DocLanguageZH)
		t.Assert(len(zhVersions), 4)
		t.Assert(zhVersions[0].Version, DocVersionLatestID)
		t.Assert(zhVersions[1].Version, "2.9.x")
		t.Assert(zhVersions[2].Version, "2.8.x")
		t.Assert(zhVersions[3].Version, "1.16.x")
		t.Assert(len(catalog.versions(DocLanguageEN)), 2)
		t.Assert(len(catalog.versions(DocLanguageBoth)), 1)

		t.Assert(len(parseDocBranches(nil)), 0)
	})
}

func Test_Doc_FetchCatalogFallback(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalAPI, originalGit := docCatalogViaAPI, docCatalogViaGit
		defer func() {
			docCatalogViaAPI, docCatalogViaGit = originalAPI, originalGit
		}()

		var gitCalled bool
		docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
			return []string{"gh-pages-lite-zh", "gh-pages-lite-zh-2.9.x"}, nil
		}
		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			gitCalled = true
			return nil, errors.New("should not be called")
		}
		catalog, source := fetchDocCatalog(ctx)
		t.Assert(source, DocCatalogSourceAPI)
		t.Assert(len(catalog.versions(DocLanguageZH)), 2)
		t.Assert(gitCalled, false)

		docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
			return nil, errors.New("rate limited")
		}
		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			return []string{"gh-pages-lite-en"}, nil
		}
		catalog, source = fetchDocCatalog(ctx)
		t.Assert(source, DocCatalogSourceGit)
		t.Assert(len(catalog.versions(DocLanguageEN)), 1)

		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			return nil, errors.New("git not found")
		}
		catalog, source = fetchDocCatalog(ctx)
		t.Assert(source, DocCatalogSourceBuiltin)
		t.Assert(len(catalog.versions(DocLanguageZH)), 12)
	})
}

func Test_Doc_NewDocSetting(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)

		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		expectedVersionDir := filepath.Join(base, "docs", "lite", "zh", "2.9.x")
		t.Assert(setting.VersionDir, expectedVersionDir)
		t.Assert(setting.DocDir, filepath.Join(expectedVersionDir, "gf-site-gh-pages-lite-zh-2.9.x"))
		t.Assert(setting.DocPartFile, setting.DocZipFile+".part")
		t.Assert(setting.DocMetaFile, setting.DocZipFile+".part.meta")

		full := NewDocSetting(cDocInput{Path: base}, docResolved{
			Edition: DocEditionFull,
			Version: DocVersionLatestID,
			Branch:  "gh-pages",
		})
		t.Assert(full.VersionDir, filepath.Join(base, "docs"))
		t.Assert(full.DocDir, filepath.Join(base, "docs", "gf-site-gh-pages"))

		proxied := NewDocSetting(cDocInput{Proxy: "https://gh-proxy.com/"}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  DocVersionLatestID,
			Branch:   "gh-pages-lite-zh",
			Proxy:    "https://gh-proxy.com/",
		})
		t.Assert(proxied.DocURL, "https://gh-proxy.com/"+docArchiveBaseURL+"gh-pages-lite-zh.zip")
	})
}

func Test_Doc_NormalizeDocProxy(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		proxy, err := normalizeDocProxy("")
		t.AssertNil(err)
		t.Assert(proxy, "")

		proxy, err = normalizeDocProxy(" https://gh-proxy.com ")
		t.AssertNil(err)
		t.Assert(proxy, "https://gh-proxy.com/")

		proxy, err = normalizeDocProxy("https://gh-proxy.com/")
		t.AssertNil(err)
		t.Assert(proxy, "https://gh-proxy.com/")

		_, err = normalizeDocProxy("gh-proxy.com")
		t.AssertNE(err, nil)
	})
}

func Test_Doc_MirrorProbes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		official := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer official.Close()

		getOnly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer getOnly.Close()

		broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer broken.Close()

		probes := probeDocMirrors(ctx, official.URL+"/archive.zip", []DocMirror{
			{Name: "official", Official: true},
			{Name: "get-only", Prefix: getOnly.URL + "/"},
			{Name: "broken", Prefix: broken.URL + "/"},
		})
		t.Assert(len(probes), 3)
		t.Assert(probes[0].Name, "official")
		t.Assert(probes[0].Reachable, true)
		t.Assert(probes[1].Name, "get-only")
		t.Assert(probes[1].Reachable, true)
		t.Assert(probes[2].Reachable, false)
		t.Assert(len(reachableDocMirrors(probes)), 2)
		t.Assert(gstr.Contains(formatDocMirrorProbes(probes), "unreachable"), true)
	})
}

func Test_Doc_ContentRange(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		start, err := parseContentRangeStart("bytes 40-99/100")
		t.AssertNil(err)
		t.Assert(start, int64(40))

		_, err = parseContentRangeStart("items 0-1/2")
		t.AssertNE(err, nil)
	})
}

func Test_Doc_DownloadResume(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("0123456789"), 10)
		var (
			lock       sync.Mutex
			gotRange   string
			gotIfRange string
		)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lock.Lock()
			gotRange = r.Header.Get("Range")
			gotIfRange = r.Header.Get("If-Range")
			lock.Unlock()
			w.Header().Set("ETag", `"etag-1"`)
			http.ServeContent(w, r, "docs.zip", time.Now(), bytes.NewReader(content))
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(os.WriteFile(setting.DocPartFile, content[:40], 0644))
		t.AssertNil(gfile.PutContents(setting.DocMetaFile, `"etag-1"`))

		t.AssertNil(setting.downloadArchive(ctx))
		lock.Lock()
		t.Assert(gotRange, "bytes=40-")
		t.Assert(gotIfRange, `"etag-1"`)
		lock.Unlock()
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
		t.Assert(gfile.Exists(setting.DocPartFile), false)
	})
}

func Test_Doc_DownloadRestartWhenServerIgnoresRange(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("abcdefghij"), 10)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, writeErr := w.Write(content); writeErr != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  DocVersionLatestID,
			Branch:   "gh-pages-lite-zh",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(os.WriteFile(setting.DocPartFile, content[:40], 0644))
		t.AssertNil(gfile.PutContents(setting.DocMetaFile, `"etag-1"`))

		t.AssertNil(setting.downloadArchive(ctx))
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
	})
}

func Test_Doc_DownloadRangeRejected(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("xyz"), 10)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.Header().Set("Content-Range", "bytes */30")
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.WriteHeader(http.StatusOK)
			if _, writeErr := w.Write(content); writeErr != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(os.WriteFile(setting.DocPartFile, content[:10], 0644))
		t.AssertNil(gfile.PutContents(setting.DocMetaFile, `"etag-1"`))

		t.AssertNil(setting.downloadArchive(ctx))
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
	})
}

func Test_Doc_DownloadHTTPError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"

		err := setting.downloadArchive(ctx)
		t.AssertNE(err, nil)
		t.Assert(gfile.Exists(setting.DocZipFile), false)
	})
}

func Test_Doc_ExtractArchive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		archiveName := "gf-site-gh-pages-lite-zh-2.9.x"
		content := buildDocTestZip(t, archiveName)
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutBytes(setting.DocZipFile, content))

		t.AssertNil(setting.extractArchive())
		t.Assert(setting.DocsReady(), true)
		t.Assert(gfile.Exists(setting.StagingDir), false)
	})
}

func Test_Doc_EnsureCorruptedArchive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutContents(setting.DocZipFile, "not a zip archive"))

		err := setting.Ensure(ctx, false)
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "--update"), true)
		t.Assert(gfile.Exists(setting.DocZipFile), false)
		t.Assert(gfile.Exists(setting.DocDir), false)
		t.Assert(gfile.Exists(setting.StagingDir), false)
	})
}

func Test_Doc_EnsureExisting(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		t.AssertNil(setting.Ensure(ctx, false))
	})
}

func Test_Doc_CleanBranch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		other := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  DocVersionLatestID,
			Branch:   "gh-pages-lite-zh",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.VersionDir, "keep.txt"), "old"))
		t.AssertNil(gfile.PutContents(filepath.Join(other.VersionDir, "keep.txt"), "new"))

		t.AssertNil(setting.CleanBranch())
		t.Assert(gfile.Exists(setting.VersionDir), false)
		t.Assert(gfile.Exists(other.VersionDir), true)
	})
}

func Test_Doc_ProgressWriter(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var buffer bytes.Buffer
		writer := newDocLogProgressWriter(&buffer, 100, 0)
		_, err := writer.Write(make([]byte, 50))
		t.AssertNil(err)
		output := buffer.String()
		t.Assert(gstr.Contains(output, "50%"), true)
		t.Assert(gstr.Contains(output, "\r"), false)

		empty := newDocLogProgressWriter(&bytes.Buffer{}, -1, 0)
		_, err = empty.Write(make([]byte, 10))
		t.AssertNil(err)
	})
}

func Test_Doc_RenderDocList(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		list, err := renderDocList(newDocCatalog(builtinDocEntries))
		t.AssertNil(err)
		t.Assert(gstr.Contains(list, "gh-pages-lite-zh"), true)
		t.Assert(gstr.Contains(list, "2.10.x*"), true)
		t.Assert(gstr.Contains(list, "gh-pages"), true)
		t.Assert(gstr.Contains(list, "LANGUAGE"), true)
	})
}

// newDocTestSetting creates a DocSetting in a temporary directory.
func newDocTestSetting(t *gtest.T, resolved docResolved) (*DocSetting, string) {
	base := gfile.Temp(guid.S())
	t.AssertNil(gfile.Mkdir(base))
	setting := NewDocSetting(cDocInput{Path: base}, resolved)
	t.AssertNil(gfile.Mkdir(setting.VersionDir))
	return setting, base
}

// buildDocTestZip builds a small documentation zip archive with the given root
// directory name.
func buildDocTestZip(t *gtest.T, rootName string) []byte {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create(rootName + "/" + docIndexFile)
	t.AssertNil(err)
	_, err = file.Write([]byte("<html>documentation</html>"))
	t.AssertNil(err)
	t.AssertNil(writer.Close())
	return buffer.Bytes()
}

func Test_Doc_IsDocInteractive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isDocInteractive(cDocInput{NoInput: true}), false)
		t.Assert(isDocInteractive(cDocInput{Lang: "zh"}), false)
		t.Assert(isDocInteractive(cDocInput{Edition: "full"}), false)
		t.Assert(isDocInteractive(cDocInput{DocVersion: "2.9.x"}), false)
		t.Assert(isDocInteractive(cDocInput{Proxy: "https://gh-proxy.com/"}), false)
		t.Assert(isDocInteractive(cDocInput{}), false)
	})
}

func Test_Doc_PromptsNonInteractive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		catalog := newDocCatalog(builtinDocEntries)
		choice := docWizardChoice{
			Language: DocLanguageEN,
			Version:  "2.8.x",
			Edition:  DocEditionLite,
			Serve:    true,
		}
		t.AssertNil(promptDocLanguage(&choice))
		t.Assert(choice.Language, DocLanguageEN)
		t.AssertNil(promptDocVersion(catalog, &choice, "v2.9.2"))
		t.Assert(choice.Version, DocVersionLatestID)
		t.AssertNil(promptDocEdition(catalog, &choice))
		t.Assert(choice.Edition, DocEditionLite)
		t.AssertNil(promptCustomDocProxy(&choice))
		t.AssertNil(promptDocServe(&choice))
		t.Assert(choice.Serve, true)

		t.AssertNil(promptDocMirror(&choice, nil))
		t.AssertNil(promptDocMirror(&choice, []DocMirrorProbe{
			{DocMirror: DocMirror{Name: "mirror", Prefix: "https://mirror/"}, Reachable: true},
		}))
		t.Assert(choice.Proxy, "https://mirror/")

		action, err := promptDocCacheAction()
		t.AssertNil(err)
		t.Assert(action, docCacheActionServe)
		retry, err := promptDocRetryDownload()
		t.AssertNil(err)
		t.Assert(retry, false)
	})
}

func Test_Doc_OptionLabels(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		label := docVersionOptionLabel(docEntry{Version: DocVersionLatestID, Size: "~210 MB"}, "v2.10.6")
		t.Assert(gstr.Contains(label, "(latest)"), true)
		t.Assert(gstr.Contains(label, "(matches project)"), true)
		t.Assert(gstr.Contains(label, "~210 MB"), true)

		t.Assert(
			docMirrorOptionLabel(DocMirrorProbe{
				DocMirror: DocMirror{Name: "official", Official: true},
				Latency:   120 * time.Millisecond,
			}),
			"official (official, 0.12s)",
		)
		t.Assert(
			docMirrorOptionLabel(DocMirrorProbe{
				DocMirror: DocMirror{Name: "mirror"},
				Latency:   250 * time.Millisecond,
			}),
			"mirror (third-party, 0.25s)",
		)
	})
}

func Test_Doc_SortMirrorProbes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		probes := []DocMirrorProbe{
			{DocMirror: DocMirror{Name: "m2", Prefix: "b"}, Reachable: true, Latency: 50 * time.Millisecond},
			{DocMirror: DocMirror{Name: "bad"}, Reachable: false, Status: 500, Err: errors.New("bad")},
			{DocMirror: DocMirror{Name: "official", Official: true}, Reachable: true, Latency: 90 * time.Millisecond},
			{DocMirror: DocMirror{Name: "m1", Prefix: "a"}, Reachable: true, Latency: 10 * time.Millisecond},
		}
		sortDocMirrorProbes(probes)
		t.Assert(probes[0].Name, "official")
		t.Assert(probes[1].Name, "m1")
		t.Assert(probes[2].Name, "m2")
		t.Assert(probes[3].Name, "bad")
	})
}

func Test_Doc_ProbeFailureDescription(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(docProbeFailure(DocMirrorProbe{Status: 403, Err: errors.New("denied")}), "HTTP 403")
		t.Assert(docProbeFailure(DocMirrorProbe{Err: errors.New("boom")}), "boom")
		t.Assert(docProbeFailure(DocMirrorProbe{}), "unknown error")
	})
}

func Test_Doc_DocMirrorLabel(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(docMirrorLabel(""), "GitHub official")
		t.Assert(docMirrorLabel("https://gh-proxy.com/"), "gh-proxy.com")
		t.Assert(docMirrorLabel("https://custom.example/"), "https://custom.example/")
	})
}

func Test_Doc_DocPromptError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(docPromptError(huh.ErrUserAborted), errDocUserCancelled)
		t.AssertNE(docPromptError(errors.New("prompt failed")), nil)
	})
}

func Test_Doc_DownloadWithoutResumeMetadata(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("resume"), 10)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(content); err != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(os.WriteFile(setting.DocPartFile, content[:10], 0644))

		t.AssertNil(setting.downloadArchive(ctx))
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
	})
}

func Test_Doc_ExtractMissingIndex(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		file, err := writer.Create("gf-site-gh-pages-lite-zh-2.9.x/readme.txt")
		t.AssertNil(err)
		_, err = file.Write([]byte("missing index"))
		t.AssertNil(err)
		t.AssertNil(writer.Close())

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutBytes(setting.DocZipFile, buffer.Bytes()))

		err = setting.extractArchive()
		t.AssertNE(err, nil)
		var corrupted *docArchiveCorruptedError
		t.Assert(errors.As(err, &corrupted), true)
	})
}

func Test_Doc_CleanAll(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutContents(filepath.Join(setting.VersionDir, "keep.txt"), "data"))

		t.AssertNil(setting.Clean())
		t.Assert(gfile.Exists(setting.BaseDir), false)
	})
}

func Test_Doc_FormatBytes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(formatDocBytes(500), "500 B")
		t.Assert(formatDocBytes(1024), "1.0 KB")
		t.Assert(formatDocBytes(1024*1024), "1.0 MB")
	})
}

func Test_Doc_AbortKeyMapAndHeader(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNE(docAbortKeyMap(), nil)
		printDocWizardHeader("")
		printDocWizardHeader("v2.9.2")
	})
}

func Test_Doc_IndexClean(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutContents(filepath.Join(base, "docs", "keep.txt"), "data"))

		out, err := Doc.Index(ctx, cDocInput{Path: base, Clean: true})
		t.AssertNil(err)
		t.AssertNE(out, nil)
		t.Assert(gfile.Exists(filepath.Join(base, "docs")), false)
	})
}

func Test_Doc_IndexList(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		out, err := Doc.Index(ctx, cDocInput{List: true})
		t.AssertNil(err)
		t.AssertNE(out, nil)
	})
}

func Test_Doc_IndexCachedDownload(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		out, err := Doc.Index(ctx, cDocInput{
			Path:       base,
			Lang:       "zh",
			DocVersion: "2.9.x",
			NoServe:    true,
		})
		t.AssertNil(err)
		t.AssertNE(out, nil)
	})
}

func Test_Doc_IndexFullEditionCached(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Edition: DocEditionFull,
			Version: DocVersionLatestID,
			Branch:  "gh-pages",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		out, err := Doc.Index(ctx, cDocInput{
			Path:       base,
			Edition:    "full",
			Lang:       "zh",
			DocVersion: "2.9.x",
			NoServe:    true,
		})
		t.AssertNil(err)
		t.AssertNE(out, nil)
	})
}

func Test_Doc_IndexInvalidInput(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		_, err := Doc.Index(ctx, cDocInput{Lang: "fr"})
		t.AssertNE(err, nil)

		_, err = Doc.Index(ctx, cDocInput{Edition: "mini"})
		t.AssertNE(err, nil)

		_, err = Doc.Index(ctx, cDocInput{Lang: "both", DocVersion: "2.9.x", NoServe: true})
		t.AssertNE(err, nil)

		_, err = Doc.Index(ctx, cDocInput{Lang: "en", DocVersion: "2.8.x", NoServe: true})
		t.AssertNE(err, nil)
	})
}

func Test_Doc_ProjectGoFrameVersion(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cwd, err := os.Getwd()
		t.AssertNil(err)
		defer func() {
			t.AssertNil(os.Chdir(cwd))
		}()

		projectDir := gfile.Temp(guid.S())
		defer gfile.RemoveAll(projectDir)
		t.AssertNil(gfile.PutContents(
			filepath.Join(projectDir, "go.mod"),
			"module demo\n\nrequire github.com/gogf/gf/v2 v2.9.2\n",
		))
		t.AssertNil(os.Chdir(projectDir))
		version, err := projectGoFrameVersion()
		t.AssertNil(err)
		t.Assert(version, "v2.9.2")

		emptyDir := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(emptyDir))
		defer gfile.RemoveAll(emptyDir)
		t.AssertNil(os.Chdir(emptyDir))
		_, err = projectGoFrameVersion()
		t.AssertNE(err, nil)
	})
}

func Test_Doc_NewDocServer(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := gfile.Temp(guid.S())
		defer gfile.RemoveAll(dir)
		t.AssertNil(gfile.Mkdir(dir))
		server, err := newDocServer(dir, 9090)
		t.AssertNil(err)
		t.Assert(server.Addr, "127.0.0.1:9090")
		t.AssertNE(server.Handler, nil)
	})
}

func Test_Doc_GitHubToken(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Setenv("GITHUB_TOKEN", "token-a")
		t.Setenv("GH_TOKEN", "token-b")
		t.Assert(docGitHubToken(), "token-a")

		t.Setenv("GITHUB_TOKEN", "")
		t.Assert(docGitHubToken(), "token-b")
	})
}

// stubDocCatalogForTest replaces remote catalog discovery with a fixed branch
// list and returns a restore function.
func stubDocCatalogForTest() func() {
	originalAPI, originalGit := docCatalogViaAPI, docCatalogViaGit
	docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
		return []string{
			"gh-pages",
			"gh-pages-lite",
			"gh-pages-lite-zh",
			"gh-pages-lite-en",
			"gh-pages-lite-zh-2.9.x",
			"gh-pages-lite-en-2.9.x",
		}, nil
	}
	docCatalogViaGit = func(ctx context.Context) ([]string, error) {
		return nil, errors.New("git should not be called")
	}
	return func() {
		docCatalogViaAPI, docCatalogViaGit = originalAPI, originalGit
	}
}

func Test_Doc_PromptsWithStubbedForm(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalCheck, originalRun, originalProbe := docPromptIsInteractive, docRunForm, docProbeMirrorsForWizard
		defer func() {
			docPromptIsInteractive, docRunForm, docProbeMirrorsForWizard = originalCheck, originalRun, originalProbe
		}()
		docPromptIsInteractive = func() bool { return true }
		docRunForm = func(form *huh.Form) error { return nil }
		docProbeMirrorsForWizard = func(
			ctx context.Context, archiveURL string, mirrors []DocMirror,
		) []DocMirrorProbe {
			return []DocMirrorProbe{
				{DocMirror: DocMirror{Name: "official", Official: true}, Reachable: true, Latency: time.Millisecond},
				{DocMirror: DocMirror{Name: "mirror", Prefix: "https://mirror/"}, Reachable: true, Latency: 2 * time.Millisecond},
			}
		}

		catalog := newDocCatalog(builtinDocEntries)
		choice := docWizardChoice{
			Language: DocLanguageZH,
			Version:  DocVersionLatestID,
			Edition:  DocEditionLite,
			Serve:    true,
		}
		t.AssertNil(promptDocLanguage(&choice))
		t.AssertNil(promptDocVersion(catalog, &choice, "v2.9.2"))
		t.AssertNil(promptDocEdition(catalog, &choice))
		t.AssertNil(promptDocMirror(&choice, nil))
		t.AssertNil(promptDocMirror(&choice, []DocMirrorProbe{
			{DocMirror: DocMirror{Name: "official", Official: true}, Reachable: true},
		}))
		t.AssertNil(promptCustomDocProxy(&choice))
		t.AssertNil(promptDocServe(&choice))

		action, err := promptDocCacheAction()
		t.AssertNil(err)
		t.Assert(action, docCacheActionServe)
		retry, err := promptDocRetryDownload()
		t.AssertNil(err)
		t.Assert(retry, true)

		choice, err = runDocWizard(ctx, catalog, docWizardChoice{
			Language: DocLanguageZH,
			Version:  DocVersionLatestID,
			Edition:  DocEditionLite,
			Serve:    true,
		}, "v2.9.2")
		t.AssertNil(err)
		t.Assert(choice.Language, DocLanguageZH)
		t.Assert(choice.Version, DocVersionLatestID)
	})
}

func Test_Doc_PromptErrors(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalCheck, originalRun := docPromptIsInteractive, docRunForm
		defer func() {
			docPromptIsInteractive, docRunForm = originalCheck, originalRun
		}()
		docPromptIsInteractive = func() bool { return true }
		choice := docWizardChoice{Language: DocLanguageZH, Version: DocVersionLatestID, Edition: DocEditionLite}

		docRunForm = func(form *huh.Form) error { return huh.ErrUserAborted }
		t.Assert(promptDocLanguage(&choice), errDocUserCancelled)

		docRunForm = func(form *huh.Form) error { return errors.New("form failed") }
		t.AssertNE(promptDocLanguage(&choice), nil)
		t.AssertNE(promptDocServe(&choice), nil)
		t.AssertNE(promptCustomDocProxy(&choice), nil)

		action, err := promptDocCacheAction()
		t.AssertNE(err, nil)
		t.Assert(action, docCacheActionCancel)

		retry, err := promptDocRetryDownload()
		t.AssertNE(err, nil)
		t.Assert(retry, false)
	})
}

func Test_Doc_FetchDocBranchesViaAPI(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		original := docAPIBranchesURL
		defer func() {
			docAPIBranchesURL = original
		}()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if _, err := w.Write([]byte(`[{"name":"gh-pages-lite-zh"},{"name":"gh-pages-lite-zh-2.9.x"}]`)); err != nil {
				return
			}
		}))
		defer server.Close()
		docAPIBranchesURL = server.URL
		branches, err := fetchDocBranchesViaAPI(ctx)
		t.AssertNil(err)
		t.Assert(len(branches), 2)
		t.Assert(branches[1], "gh-pages-lite-zh-2.9.x")

		errorServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer errorServer.Close()
		docAPIBranchesURL = errorServer.URL
		_, err = fetchDocBranchesViaAPI(ctx)
		t.AssertNE(err, nil)

		invalidServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := w.Write([]byte("not-json")); err != nil {
				return
			}
		}))
		defer invalidServer.Close()
		docAPIBranchesURL = invalidServer.URL
		_, err = fetchDocBranchesViaAPI(ctx)
		t.AssertNE(err, nil)

		emptyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := w.Write([]byte(`[]`)); err != nil {
				return
			}
		}))
		defer emptyServer.Close()
		docAPIBranchesURL = emptyServer.URL
		_, err = fetchDocBranchesViaAPI(ctx)
		t.AssertNE(err, nil)
	})
}

func Test_Doc_FetchDocBranchesViaGit(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		if runtime.GOOS == "windows" {
			t.Skip("fake git script requires a POSIX shell")
			return
		}
		gitDir := gfile.Temp(guid.S())
		t.AssertNil(gfile.Mkdir(gitDir))
		defer gfile.RemoveAll(gitDir)
		gitPath := filepath.Join(gitDir, "git")
		t.AssertNil(gfile.PutContents(
			gitPath,
			"#!/bin/sh\nprintf 'abc\\trefs/heads/gh-pages-lite-zh\\ndef\\trefs/heads/gh-pages-lite-zh-2.9.x\\n'\n",
		))
		t.AssertNil(os.Chmod(gitPath, 0755))
		t.Setenv("PATH", gitDir+string(os.PathListSeparator)+os.Getenv("PATH"))

		branches, err := fetchDocBranchesViaGit(ctx)
		t.AssertNil(err)
		t.Assert(len(branches), 2)
		t.Assert(branches[0], "gh-pages-lite-zh")
		t.Assert(branches[1], "gh-pages-lite-zh-2.9.x")

		t.AssertNil(gfile.PutContents(gitPath, "#!/bin/sh\nexit 1\n"))
		_, err = fetchDocBranchesViaGit(ctx)
		t.AssertNE(err, nil)

		t.AssertNil(gfile.PutContents(gitPath, "#!/bin/sh\nexit 0\n"))
		_, err = fetchDocBranchesViaGit(ctx)
		t.AssertNE(err, nil)
	})
}

func Test_Doc_DownloadInvalidURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = "://invalid-url"
		t.AssertNE(setting.downloadArchive(ctx), nil)
	})
}

func Test_Doc_DownloadUnexpectedContentRange(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("range"), 4)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.Header().Set("Content-Range", "bytes 0-9/20")
				w.WriteHeader(http.StatusPartialContent)
				if _, err := w.Write(content[:10]); err != nil {
					return
				}
				return
			}
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(content); err != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(os.WriteFile(setting.DocPartFile, content[:10], 0644))
		t.AssertNil(gfile.PutContents(setting.DocMetaFile, `"etag-1"`))

		t.AssertNil(setting.downloadArchive(ctx))
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
	})
}

func Test_Doc_EnsureInteractiveRetry(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalCheck, originalRun := docPromptIsInteractive, docRunForm
		defer func() {
			docPromptIsInteractive, docRunForm = originalCheck, originalRun
		}()
		docPromptIsInteractive = func() bool { return true }
		docRunForm = func(form *huh.Form) error { return nil }

		archive := buildDocTestZip(t, "gf-site-gh-pages-lite-zh-2.9.x")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(archive); err != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"
		t.AssertNil(gfile.PutContents(setting.DocZipFile, "corrupted archive"))

		t.AssertNil(setting.Ensure(ctx, true))
		t.Assert(setting.DocsReady(), true)
	})
}

func Test_Doc_IndexInteractive(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restoreCatalog := stubDocCatalogForTest()
		defer restoreCatalog()
		originalInteractive := docIsInteractive
		originalCheck, originalRun, originalProbe := docPromptIsInteractive, docRunForm, docProbeMirrorsForWizard
		defer func() {
			docIsInteractive = originalInteractive
			docPromptIsInteractive, docRunForm, docProbeMirrorsForWizard = originalCheck, originalRun, originalProbe
		}()
		docIsInteractive = func(in cDocInput) bool { return true }
		docPromptIsInteractive = func() bool { return true }
		docRunForm = func(form *huh.Form) error { return nil }
		docProbeMirrorsForWizard = func(
			ctx context.Context, archiveURL string, mirrors []DocMirror,
		) []DocMirrorProbe {
			return []DocMirrorProbe{
				{DocMirror: DocMirror{Name: "official", Official: true}, Reachable: true},
			}
		}

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  DocVersionLatestID,
			Branch:   "gh-pages-lite-zh",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		out, err := Doc.Index(ctx, cDocInput{Path: base, NoServe: true})
		t.AssertNil(err)
		t.AssertNE(out, nil)
	})
}

func Test_Doc_IndexEnsureError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.AssertNil(gfile.PutContents(setting.DocZipFile, "corrupted archive"))

		_, err := Doc.Index(ctx, cDocInput{
			Path:       base,
			Lang:       "zh",
			DocVersion: "2.9.x",
			NoServe:    true,
		})
		t.AssertNE(err, nil)
	})
}

func Test_Doc_IndexServeError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		restore := stubDocCatalogForTest()
		defer restore()

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		listener, err := net.Listen("tcp", "0.0.0.0:0")
		t.AssertNil(err)
		defer listener.Close()
		port := listener.Addr().(*net.TCPAddr).Port

		_, err = Doc.Index(ctx, cDocInput{
			Path:       base,
			Lang:       "zh",
			DocVersion: "2.9.x",
			Port:       port,
		})
		t.AssertNE(err, nil)
	})
}

func Test_Doc_BoolOptionsAreOrphan(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		command, err := gcmd.NewFromObject(cDoc{})
		t.AssertNil(err)
		orphanOptions := make(map[string]bool)
		for _, arg := range command.Arguments {
			orphanOptions[arg.Name] = arg.Orphan
		}
		for _, name := range []string{"update", "clean", "list", "no-serve", "no-input"} {
			t.Assert(orphanOptions[name], true)
		}
	})
}

func Test_Doc_NormalizeDocSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		cases := []struct {
			name  string
			input string
			want  string
			isErr bool
		}{
			{"empty", "", "", false},
			{"https", " https://internal.example/docs.zip ", "https://internal.example/docs.zip", false},
			{"http", "http://internal.example/docs.zip", "http://internal.example/docs.zip", false},
			{"bad-scheme", "ftp://internal.example/docs.zip", "", true},
			{"missing-host", "https://", "", true},
			{"relative", "docs.zip", "", true},
		}
		for _, item := range cases {
			got, err := normalizeDocSource(item.input)
			if item.isErr {
				t.AssertNE(err, nil)
				continue
			}
			t.AssertNil(err)
			t.Assert(got, item.want)
		}
	})
}

func Test_Doc_NewDocSettingCustomURL(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting := NewDocSetting(cDocInput{}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
			URL:      "https://internal.example/docs.zip",
		})
		t.Assert(setting.DocURL, "https://internal.example/docs.zip")

		official := NewDocSetting(cDocInput{}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.Assert(official.DocURL, docArchiveBaseURL+"gh-pages-lite-zh-2.9.x"+docArchiveSuffix)
	})
}

func Test_Doc_IsInteractiveWithSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isDocInteractive(cDocInput{Source: "https://internal.example/docs.zip"}), false)
	})
}

func Test_Doc_IndexCustomSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalAPI, originalGit := docCatalogViaAPI, docCatalogViaGit
		defer func() { docCatalogViaAPI, docCatalogViaGit = originalAPI, originalGit }()
		catalogCalled := false
		docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("api should not be called")
		}
		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("git should not be called")
		}

		archive := buildDocTestZip(t, "gf-site-gh-pages-lite-zh-2.9.x")
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(archive); err != nil {
				return
			}
		}))
		defer server.Close()

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)

		_, err := Doc.Index(ctx, cDocInput{
			Path:       base,
			DocVersion: "2.9.x",
			Source:     server.URL + "/custom-docs.zip",
			NoServe:    true,
		})
		t.AssertNil(err)
		t.Assert(catalogCalled, false)

		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.Assert(setting.DocsReady(), true)
	})
}

func Test_Doc_IndexSourceProxyConflict(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)

		_, err := Doc.Index(ctx, cDocInput{
			Path:    base,
			Source:  "https://internal.example/docs.zip",
			Proxy:   "https://ghfast.top/",
			NoServe: true,
		})
		t.AssertNE(err, nil)
		t.Assert(gstr.Contains(err.Error(), "--source and --proxy"), true)
	})
}

func Test_Doc_IndexInvalidSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)

		_, err := Doc.Index(ctx, cDocInput{
			Path:    base,
			Source:  "ftp://internal.example/docs.zip",
			NoServe: true,
		})
		t.AssertNE(err, nil)
	})
}

func Test_Doc_ScanLocalDocs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)

		for _, resolved := range []docResolved{
			{Language: DocLanguageZH, Edition: DocEditionLite, Version: DocVersionLatestID, Branch: "gh-pages-lite-zh"},
			{Language: DocLanguageZH, Edition: DocEditionLite, Version: "2.9.x", Branch: "gh-pages-lite-zh-2.9.x"},
			{Language: DocLanguageEN, Edition: DocEditionLite, Version: "2.9.x", Branch: "gh-pages-lite-en-2.9.x"},
			{Language: DocLanguageBoth, Edition: DocEditionFull, Branch: docBranchFull},
		} {
			setting := NewDocSetting(cDocInput{Path: base}, resolved)
			t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))
		}
		// A directory without index.html is not a usable documentation copy.
		t.AssertNil(gfile.Mkdir(filepath.Join(
			base, "docs", "lite", "zh", "2.8.x", "gf-site-gh-pages-lite-zh-2.8.x",
		)))

		docs, err := scanLocalDocs(docBaseDir(base))
		t.AssertNil(err)
		t.Assert(len(docs), 4)
		t.Assert(docs[0].Language, DocLanguageZH)
		t.Assert(docs[0].Version, DocVersionLatestID)
		t.Assert(docs[0].Edition, DocEditionLite)
		t.Assert(docs[1].Version, "2.9.x")
		t.Assert(docs[2].Language, DocLanguageEN)
		t.Assert(docs[3].Edition, DocEditionFull)
		t.Assert(docs[3].Language, DocLanguageBoth)

		table, err := renderLocalDocs(docs)
		t.AssertNil(err)
		t.Assert(gstr.Contains(table, "LANGUAGE"), true)
		t.Assert(gstr.Contains(table, "all versions"), false)
		t.Assert(gstr.Contains(table, "full"), true)
	})
}

func Test_Doc_ExistingDocSetting(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		got, choice, ok := existingDocSetting(cDocInput{
			Path: base, Lang: "zh", DocVersion: "2.9.x",
		}, "", "")
		t.Assert(ok, true)
		t.Assert(got.DocDir, setting.DocDir)
		t.Assert(choice.Version, "2.9.x")

		_, _, ok = existingDocSetting(cDocInput{
			Path: base, Lang: "zh", DocVersion: "2.8.x",
		}, "", "")
		t.Assert(ok, false)
	})
}

func Test_Doc_IndexReuseLocalDocs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalAPI, originalGit := docCatalogViaAPI, docCatalogViaGit
		defer func() { docCatalogViaAPI, docCatalogViaGit = originalAPI, originalGit }()
		catalogCalled := false
		docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("api should not be called")
		}
		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("git should not be called")
		}

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		out, err := Doc.Index(ctx, cDocInput{
			Path:       base,
			Lang:       "zh",
			DocVersion: "2.9.x",
			NoServe:    true,
		})
		t.AssertNil(err)
		t.AssertNE(out, nil)
		t.Assert(catalogCalled, false)
	})
}

func Test_Doc_IndexInteractiveLocalDocs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalAPI, originalGit := docCatalogViaAPI, docCatalogViaGit
		originalInteractive := docIsInteractive
		originalCheck, originalRun := docPromptIsInteractive, docRunForm
		defer func() {
			docCatalogViaAPI, docCatalogViaGit = originalAPI, originalGit
			docIsInteractive = originalInteractive
			docPromptIsInteractive, docRunForm = originalCheck, originalRun
		}()
		catalogCalled := false
		docCatalogViaAPI = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("api should not be called")
		}
		docCatalogViaGit = func(ctx context.Context) ([]string, error) {
			catalogCalled = true
			return nil, errors.New("git should not be called")
		}
		docIsInteractive = func(in cDocInput) bool { return true }
		docPromptIsInteractive = func() bool { return true }
		docRunForm = func(form *huh.Form) error { return nil }

		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		setting := NewDocSetting(cDocInput{Path: base}, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  DocVersionLatestID,
			Branch:   "gh-pages-lite-zh",
		})
		t.AssertNil(gfile.PutContents(filepath.Join(setting.DocDir, docIndexFile), "<html/>"))

		out, err := Doc.Index(ctx, cDocInput{Path: base, NoServe: true})
		t.AssertNil(err)
		t.AssertNE(out, nil)
		t.Assert(catalogCalled, false)
	})
}

func Test_Doc_PromptDocLocalDocs(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		originalCheck, originalRun := docPromptIsInteractive, docRunForm
		defer func() { docPromptIsInteractive, docRunForm = originalCheck, originalRun }()
		docPromptIsInteractive = func() bool { return true }
		docRunForm = func(form *huh.Form) error { return nil }

		docs := []localDoc{
			{Language: DocLanguageZH, Version: DocVersionLatestID, Edition: DocEditionLite, DocDir: "/docs/zh/2.10.x"},
			{Language: DocLanguageEN, Version: "2.9.x", Edition: DocEditionLite, DocDir: "/docs/en/2.9.x"},
		}
		selected, download, err := promptDocLocalDocs(docs)
		t.AssertNil(err)
		t.Assert(download, false)
		t.Assert(selected.DocDir, docs[0].DocDir)
		t.Assert(docLocalLabel(docs[0]), "Chinese 2.10.x (lite)")

		_, download, err = promptDocLocalDocs(nil)
		t.AssertNil(err)
		t.Assert(download, true)
	})
}

func Test_Doc_CleanURLHandler(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		dir := gfile.Temp(guid.S())
		defer gfile.RemoveAll(dir)
		t.AssertNil(gfile.PutContents(filepath.Join(dir, "index.html"), "home"))
		t.AssertNil(gfile.PutContents(filepath.Join(dir, "preface.html"), "preface"))
		t.AssertNil(gfile.PutContents(filepath.Join(dir, "docs", "cli.html"), "cli"))
		t.AssertNil(gfile.PutContents(filepath.Join(dir, "docs", "guide", "index.html"), "guide"))
		t.AssertNil(gfile.PutContents(filepath.Join(dir, "assets", "app.css"), "css"))

		handler, err := newDocFileHandler(dir)
		t.AssertNil(err)
		request := func(path string) (int, string) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
			return recorder.Code, recorder.Body.String()
		}

		code, body := request("/")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "home")

		code, body = request("/preface")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "preface")

		code, body = request("/docs/cli")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "cli")

		code, body = request("/docs/cli/")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "cli")

		code, body = request("/docs/guide/")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "guide")

		code, body = request("/assets/app.css")
		t.Assert(code, http.StatusOK)
		t.Assert(body, "css")

		code, _ = request("/missing")
		t.Assert(code, http.StatusNotFound)

		code, _ = request("/../../etc/passwd")
		t.Assert(code, http.StatusNotFound)
	})
}

func Test_Doc_CatalogPrefersVersionedBranch(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, branches := range [][]string{
			{"gh-pages-lite-zh", "gh-pages-lite-zh-2.10.x"},
			{"gh-pages-lite-zh-2.10.x", "gh-pages-lite-zh"},
		} {
			catalog := newDocCatalog(parseDocBranches(branches))
			entry, ok := catalog.entry(DocLanguageZH, DocVersionLatestID)
			t.Assert(ok, true)
			t.Assert(entry.Branch, "gh-pages-lite-zh-2.10.x")
		}
	})
}

func Test_Doc_DownloadResumeAfterInterruption(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		content := bytes.Repeat([]byte("resume-data"), 100)
		var (
			lock     sync.Mutex
			requests int
			gotRange string
		)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lock.Lock()
			requests++
			current := requests
			lock.Unlock()
			w.Header().Set("ETag", `"etag-1"`)
			if current == 1 {
				w.Header().Set("Content-Length", strconv.Itoa(len(content)))
				w.WriteHeader(http.StatusOK)
				if _, err := w.Write(content[:300]); err != nil {
					return
				}
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
				if hijacker, ok := w.(http.Hijacker); ok {
					conn, _, err := hijacker.Hijack()
					if err != nil {
						return
					}
					if err = conn.Close(); err != nil {
						return
					}
				}
				return
			}

			rangeHeader := r.Header.Get("Range")
			lock.Lock()
			gotRange = rangeHeader
			lock.Unlock()
			start := 0
			if rangeHeader != "" {
				rangeValue := strings.TrimPrefix(rangeHeader, "bytes=")
				startValue := strings.SplitN(rangeValue, "-", 2)[0]
				parsed, err := strconv.Atoi(startValue)
				if err != nil {
					http.Error(w, "invalid range", http.StatusBadRequest)
					return
				}
				start = parsed
			}
			if start >= len(content) {
				http.Error(w, "range out of bounds", http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(content)-1, len(content)))
			w.Header().Set("Content-Length", strconv.Itoa(len(content)-start))
			w.WriteHeader(http.StatusPartialContent)
			if _, err := w.Write(content[start:]); err != nil {
				return
			}
		}))
		defer server.Close()

		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		setting.DocURL = server.URL + "/docs.zip"

		t.AssertNE(setting.downloadArchive(ctx), nil)
		info, err := os.Stat(setting.DocPartFile)
		t.AssertNil(err)
		t.Assert(info.Size() > 0, true)
		t.Assert(gfile.Exists(setting.DocMetaFile), true)

		t.AssertNil(setting.downloadArchive(ctx))
		lock.Lock()
		t.Assert(gotRange, fmt.Sprintf("bytes=%d-", info.Size()))
		lock.Unlock()
		t.Assert(bytes.Equal(gfile.GetBytes(setting.DocZipFile), content), true)
		t.Assert(gfile.Exists(setting.DocMetaFile), false)
	})
}

func Test_Doc_ExtractCustomRootDir(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setting, base := newDocTestSetting(t, docResolved{
			Language: DocLanguageZH,
			Edition:  DocEditionLite,
			Version:  "2.9.x",
			Branch:   "gh-pages-lite-zh-2.9.x",
		})
		defer gfile.RemoveAll(base)
		t.AssertNil(gfile.PutBytes(
			setting.DocZipFile, buildDocTestZip(t, "custom-docs-root"),
		))

		t.AssertNil(setting.extractArchive())
		t.Assert(setting.DocsReady(), true)
	})
}

func Test_Doc_IndexListWithSource(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		base := gfile.Temp(guid.S())
		defer gfile.RemoveAll(base)
		_, err := Doc.Index(ctx, cDocInput{
			Path:   base,
			List:   true,
			Source: "https://internal.example/docs.zip",
		})
		t.AssertNE(err, nil)
	})
}

func Test_Doc_LogProgressWriterIgnoresOutputError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		writer := newDocLogProgressWriter(failingDocWriter{}, 10, 0)
		n, err := writer.Write(bytes.Repeat([]byte("x"), 100))
		t.AssertNil(err)
		t.Assert(n, 100)
	})
}

// failingDocWriter always fails writes, simulating a closed stdout.
type failingDocWriter struct{}

// Write implements io.Writer.
func (failingDocWriter) Write(p []byte) (int, error) {
	return 0, errors.New("closed")
}
