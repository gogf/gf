// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements local documentation cache discovery, so that already
// downloaded documentation can be detected before any network request.

package cmd

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"text/tabwriter"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gfile"
)

// localDoc describes one downloaded documentation copy in the local cache.
type localDoc struct {
	// Language is the documentation language, empty for the full edition.
	Language DocLanguage
	// Version is the documentation version identifier, empty for the full edition.
	Version string
	// Edition is the lite or full archive edition.
	Edition DocEdition
	// Branch is the gf-site branch the archive came from.
	Branch string
	// DocDir is the extracted documentation directory.
	DocDir string
}

// scanLocalDocs scans the documentation cache and returns every downloaded
// documentation copy sorted by language and version.
func scanLocalDocs(baseDir string) ([]localDoc, error) {
	var docs []localDoc
	liteRoot := filepath.Join(baseDir, "lite")
	for _, language := range []DocLanguage{DocLanguageZH, DocLanguageEN, DocLanguageBoth} {
		languageDir := filepath.Join(liteRoot, string(language))
		if !gfile.IsDir(languageDir) {
			continue
		}
		versionDirs, err := gfile.ScanDir(languageDir, "*", false)
		if err != nil {
			return nil, gerror.Wrapf(err, "scan documentation directory %s", languageDir)
		}
		for _, versionDir := range versionDirs {
			if !gfile.IsDir(versionDir) {
				continue
			}
			branchDirs, err := gfile.ScanDir(versionDir, "*", false)
			if err != nil {
				return nil, gerror.Wrapf(err, "scan documentation directory %s", versionDir)
			}
			for _, branchDir := range branchDirs {
				if !gfile.Exists(filepath.Join(branchDir, docIndexFile)) {
					continue
				}
				docs = append(docs, localDoc{
					Language: language,
					Version:  filepath.Base(versionDir),
					Edition:  DocEditionLite,
					Branch:   filepath.Base(branchDir),
					DocDir:   branchDir,
				})
			}
		}
	}
	fullDir := filepath.Join(baseDir, GitName+"-"+docBranchFull)
	if gfile.Exists(filepath.Join(fullDir, docIndexFile)) {
		docs = append(docs, localDoc{
			Language: DocLanguageBoth,
			Edition:  DocEditionFull,
			Branch:   docBranchFull,
			DocDir:   fullDir,
		})
	}
	sort.SliceStable(docs, func(i, j int) bool {
		return localDocSortKey(docs[i]) < localDocSortKey(docs[j])
	})
	return docs, nil
}

// localDocSortKey builds a deterministic ordering key: language first, then the
// latest version, then the version number descending, then lite before full.
func localDocSortKey(doc localDoc) string {
	major, minor := docVersionNumbers(doc.Version)
	latestFlag, editionOrder := 1, 0
	if doc.Version == DocVersionLatestID {
		latestFlag = 0
	}
	if doc.Edition == DocEditionFull {
		editionOrder = 1
	}
	return fmt.Sprintf(
		"%d|%d|%d|%04d|%04d|%s",
		docLanguageOrder(doc.Language), latestFlag, editionOrder, 1000-major, 1000-minor, doc.Version,
	)
}

// renderLocalDocs renders the local documentation list as an aligned table.
func renderLocalDocs(docs []localDoc) (string, error) {
	var buffer bytes.Buffer
	writer := tabwriter.NewWriter(&buffer, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "LANGUAGE\tVERSION\tEDITION\tDIRECTORY"); err != nil {
		return "", gerror.Wrap(err, "render local documentation list header")
	}
	for _, doc := range docs {
		version := doc.Version
		if version == "" {
			version = "-"
		}
		if _, err := fmt.Fprintf(
			writer, "%s\t%s\t%s\t%s\n", doc.Language, version, doc.Edition, doc.DocDir,
		); err != nil {
			return "", gerror.Wrap(err, "render local documentation entry")
		}
	}
	if err := writer.Flush(); err != nil {
		return "", gerror.Wrap(err, "flush local documentation list")
	}
	return buffer.String(), nil
}

// existingDocSetting resolves the requested selection against the built-in
// catalog and reports whether that documentation is already downloaded. It
// performs no network request, so it is used to short-circuit the command.
func existingDocSetting(
	in cDocInput, proxy, source string,
) (*DocSetting, docWizardChoice, bool) {
	language, err := parseDocLanguage(in.Lang)
	if err != nil {
		return nil, docWizardChoice{}, false
	}
	edition, err := parseDocEdition(in.Edition)
	if err != nil {
		return nil, docWizardChoice{}, false
	}
	projectVersion, projectErr := projectGoFrameVersion()
	if projectErr != nil {
		projectVersion = ""
	}
	catalog := newDocCatalog(builtinDocEntries)
	version, _, err := resolveDocVersion(catalog, language, in.DocVersion, projectVersion)
	if err != nil {
		return nil, docWizardChoice{}, false
	}
	branch, err := resolveDocBranch(catalog, language, edition, version)
	if err != nil {
		return nil, docWizardChoice{}, false
	}
	choice := docWizardChoice{
		Language: language,
		Version:  version,
		Edition:  edition,
		Proxy:    proxy,
		URL:      source,
		Serve:    !in.NoServe,
	}
	setting := NewDocSetting(in, docResolved{
		Language: language,
		Edition:  edition,
		Version:  version,
		Branch:   branch,
		Proxy:    proxy,
		URL:      source,
	})
	return setting, choice, setting.DocsReady()
}
