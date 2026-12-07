// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines the documentation catalog, version resolution and the
// remote branch discovery used by the `gf doc` command.

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gproc"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
)

// DocLanguage is the documentation language selection.
type DocLanguage string

const (
	// DocLanguageZH selects the Chinese documentation.
	DocLanguageZH DocLanguage = "zh"
	// DocLanguageEN selects the English documentation.
	DocLanguageEN DocLanguage = "en"
	// DocLanguageBoth selects the combined Chinese and English documentation.
	DocLanguageBoth DocLanguage = "both"
)

// DocEdition is the archive edition of the documentation download.
type DocEdition string

const (
	// DocEditionLite downloads only the selected language and version archive.
	DocEditionLite DocEdition = "lite"
	// DocEditionFull downloads the complete gh-pages archive for compatibility.
	DocEditionFull DocEdition = "full"
)

const (
	// DocVersionAuto resolves the documentation version from the project go.mod.
	DocVersionAuto = "auto"
	// DocVersionLatest selects the newest available documentation.
	DocVersionLatest = "latest"
	// DocVersionLatestID is the concrete version stored in the latest branches.
	// It must be bumped together with the gf-site latest-branch release, before
	// the unversioned branches are updated to the next documentation version.
	DocVersionLatestID = "2.10.x"
	// docBranchFull is the complete gh-pages branch.
	docBranchFull = "gh-pages"
	// docRepository is the GitHub repository hosting the documentation branches.
	docRepository = "gogf/gf-site"
	// docArchiveBaseURL is the archive download prefix of the documentation repository.
	docArchiveBaseURL = "https://github.com/gogf/gf-site/archive/refs/heads/"
	// docAPITimeout bounds the GitHub REST branch query.
	docAPITimeout = 5 * time.Second
	// docGitTimeout bounds the `git ls-remote` branch query.
	docGitTimeout = 10 * time.Second
)

// DocCatalogSource identifies where the documentation catalog came from.
type DocCatalogSource string

const (
	// DocCatalogSourceBuiltin means the offline built-in catalog is used.
	DocCatalogSourceBuiltin DocCatalogSource = "builtin"
	// DocCatalogSourceAPI means the catalog was read from the GitHub REST API.
	DocCatalogSourceAPI DocCatalogSource = "github-api"
	// DocCatalogSourceGit means the catalog was read from `git ls-remote`.
	DocCatalogSourceGit DocCatalogSource = "git ls-remote"
)

// docEntry describes one downloadable lite documentation archive.
type docEntry struct {
	// Language is the documentation language of this entry.
	Language DocLanguage
	// Version is the documentation version identifier, like "2.9.x".
	Version string
	// Branch is the gf-site branch storing this archive.
	Branch string
	// Size is the estimated archive size label, empty when unknown.
	Size string
}

// docCatalog contains all downloadable documentation entries.
type docCatalog struct {
	// entries are sorted by language, latest flag and version descending.
	entries []docEntry
}

// builtinDocEntries is the offline fallback catalog. Keep it in sync with the
// branches published by https://github.com/gogf/gf-site.
var builtinDocEntries = []docEntry{
	{DocLanguageZH, DocVersionLatestID, "gh-pages-lite-zh", "~210 MB"},
	{DocLanguageEN, DocVersionLatestID, "gh-pages-lite-en", "~261 MB"},
	{DocLanguageBoth, DocVersionLatestID, "gh-pages-lite", "~472 MB"},
	{DocLanguageZH, "2.9.x", "gh-pages-lite-zh-2.9.x", "~184 MB"},
	{DocLanguageEN, "2.9.x", "gh-pages-lite-en-2.9.x", "~181 MB"},
	{DocLanguageZH, "2.8.x", "gh-pages-lite-zh-2.8.x", "~182 MB"},
	{DocLanguageZH, "2.7.x", "gh-pages-lite-zh-2.7.x", ""},
	{DocLanguageZH, "2.6.x", "gh-pages-lite-zh-2.6.x", ""},
	{DocLanguageZH, "2.5.x", "gh-pages-lite-zh-2.5.x", ""},
	{DocLanguageZH, "2.4.x", "gh-pages-lite-zh-2.4.x", ""},
	{DocLanguageZH, "2.3.x", "gh-pages-lite-zh-2.3.x", ""},
	{DocLanguageZH, "2.2.x", "gh-pages-lite-zh-2.2.x", ""},
	{DocLanguageZH, "2.1.x", "gh-pages-lite-zh-2.1.x", ""},
	{DocLanguageZH, "2.0.x", "gh-pages-lite-zh-2.0.x", ""},
	{DocLanguageZH, "1.16.x", "gh-pages-lite-zh-1.16.x", "~98 MB"},
}

var (
	// docAPIBranchesURL is the GitHub REST endpoint listing documentation branches.
	docAPIBranchesURL = "https://api.github.com/repos/" + docRepository + "/branches?per_page=100"
	// docRepositoryGitURL is the git endpoint used as the second branch discovery source.
	docRepositoryGitURL = "https://github.com/" + docRepository + ".git"
	// docCatalogViaAPI is replaceable for tests.
	docCatalogViaAPI = fetchDocBranchesViaAPI
	// docCatalogViaGit is replaceable for tests.
	docCatalogViaGit = fetchDocBranchesViaGit
	// docCatalogHTTPClient is replaceable for tests.
	docCatalogHTTPClient = &http.Client{Timeout: docAPITimeout}
)

// parseDocLanguage validates and normalizes a documentation language value.
func parseDocLanguage(raw string) (DocLanguage, error) {
	language := DocLanguage(strings.ToLower(strings.TrimSpace(raw)))
	switch language {
	case "":
		return DocLanguageZH, nil
	case DocLanguageZH, DocLanguageEN, DocLanguageBoth:
		return language, nil
	default:
		return "", gerror.Newf(
			`invalid documentation language %q, allowed values: zh, en, both`, raw,
		)
	}
}

// parseDocEdition validates and normalizes a documentation edition value.
func parseDocEdition(raw string) (DocEdition, error) {
	edition := DocEdition(strings.ToLower(strings.TrimSpace(raw)))
	switch edition {
	case "":
		return DocEditionLite, nil
	case DocEditionLite, DocEditionFull:
		return edition, nil
	default:
		return "", gerror.Newf(
			`invalid documentation edition %q, allowed values: lite, full`, raw,
		)
	}
}

// parseProjectDocVersion converts a concrete GoFrame version into the
// documentation version identifier, for example "v2.9.2" into "2.9.x".
func parseProjectDocVersion(raw string) (string, error) {
	version := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if version == "" {
		return "", gerror.New("empty project version")
	}
	matches, err := gregex.MatchString(`^(\d+)\.(\d+)\.`, version)
	if err != nil {
		return "", gerror.Wrapf(err, `parse project version %q`, raw)
	}
	if len(matches) < 3 {
		return "", gerror.Newf(`invalid project version %q`, raw)
	}
	return matches[1] + "." + matches[2] + ".x", nil
}

// projectGoFrameVersion reads the GoFrame version required by the go.mod file
// in the current directory.
func projectGoFrameVersion() (string, error) {
	goModPath := gfile.Join(gfile.Pwd(), "go.mod")
	if !gfile.Exists(goModPath) {
		return "", gerror.New("cannot find go.mod")
	}
	return parseGoFrameVersionFromGoMod(gfile.GetContents(goModPath))
}

// newDocCatalog deduplicates and sorts documentation entries. When the moving
// latest branch and an immutable versioned snapshot branch map to the same
// version, the snapshot branch wins so a version never silently serves newer
// content.
func newDocCatalog(entries []docEntry) docCatalog {
	var (
		seen   = make(map[string]int, len(entries))
		merged = make([]docEntry, 0, len(entries))
	)
	for _, entry := range entries {
		key := string(entry.Language) + "|" + entry.Version
		if index, ok := seen[key]; ok {
			if docBranchIsVersioned(entry.Branch) && !docBranchIsVersioned(merged[index].Branch) {
				merged[index] = entry
			}
			continue
		}
		seen[key] = len(merged)
		merged = append(merged, entry)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return docEntrySortKey(merged[i]) < docEntrySortKey(merged[j])
	})
	return docCatalog{entries: merged}
}

// docBranchIsVersioned reports whether a gf-site branch is a versioned
// documentation snapshot, for example "gh-pages-lite-zh-2.9.x".
func docBranchIsVersioned(branch string) bool {
	matches, err := gregex.MatchString(`^gh-pages-lite-(zh|en)-\d+\.\d+\.x$`, branch)
	return err == nil && len(matches) > 1
}

// docEntrySortKey builds a deterministic ordering key: language first, then
// the latest entry, then the version number descending.
func docEntrySortKey(entry docEntry) string {
	major, minor := docVersionNumbers(entry.Version)
	latestFlag := 1
	if entry.Version == DocVersionLatestID {
		latestFlag = 0
	}
	return fmt.Sprintf(
		"%d|%d|%04d|%04d", docLanguageOrder(entry.Language), latestFlag, 1000-major, 1000-minor,
	)
}

// docLanguageOrder defines the display order of documentation languages.
func docLanguageOrder(language DocLanguage) int {
	switch language {
	case DocLanguageZH:
		return 0
	case DocLanguageEN:
		return 1
	case DocLanguageBoth:
		return 2
	default:
		return 3
	}
}

// docVersionNumbers extracts the major and minor numbers from a documentation
// version identifier like "2.9.x".
func docVersionNumbers(version string) (major, minor int) {
	matches, err := gregex.MatchString(`^(\d+)\.(\d+)\.`, version)
	if err != nil || len(matches) < 3 {
		return 0, 0
	}
	major, err = strconv.Atoi(matches[1])
	if err != nil {
		return 0, 0
	}
	minor, err = strconv.Atoi(matches[2])
	if err != nil {
		return 0, 0
	}
	return major, minor
}

// versions returns the documentation versions of one language, including the
// latest entry.
func (c docCatalog) versions(language DocLanguage) []docEntry {
	entries := make([]docEntry, 0, len(c.entries))
	for _, entry := range c.entries {
		if entry.Language == language {
			entries = append(entries, entry)
		}
	}
	return entries
}

// entry returns the documentation entry of one language and version.
func (c docCatalog) entry(language DocLanguage, version string) (docEntry, bool) {
	for _, entry := range c.entries {
		if entry.Language == language && entry.Version == version {
			return entry, true
		}
	}
	return docEntry{}, false
}

// branch returns the gf-site branch of one language and version.
func (c docCatalog) branch(language DocLanguage, version string) (string, bool) {
	entry, ok := c.entry(language, version)
	if !ok {
		return "", false
	}
	return entry.Branch, true
}

// resolveDocVersion resolves the requested documentation version. The second
// return value is a user-facing notice, empty when no notice is needed.
func resolveDocVersion(
	catalog docCatalog, language DocLanguage, requested, projectVersion string,
) (version string, notice string, err error) {
	requested = strings.TrimSpace(requested)
	switch requested {
	case "", DocVersionAuto:
		if projectVersion != "" {
			projectDocVersion, parseErr := parseProjectDocVersion(projectVersion)
			if parseErr == nil {
				if _, ok := catalog.entry(language, projectDocVersion); ok {
					return projectDocVersion, "", nil
				}
				return DocVersionLatestID, fmt.Sprintf(
					"Project version %s has no matching documentation, using the latest version.",
					projectVersion,
				), nil
			}
		}
		return DocVersionLatestID, "", nil
	case DocVersionLatest:
		return DocVersionLatestID, "", nil
	default:
		return requested, "", nil
	}
}

// resolveDocBranch maps a language, edition and version to a gf-site branch.
// Explicit unsupported combinations return an error instead of falling back.
func resolveDocBranch(
	catalog docCatalog, language DocLanguage, edition DocEdition, version string,
) (string, error) {
	if edition == DocEditionFull {
		return docBranchFull, nil
	}
	if version == "" {
		version = DocVersionLatestID
	}
	if language == DocLanguageBoth && version != DocVersionLatestID {
		return "", gerror.Newf(
			`language "both" only supports the latest documentation version, got %q`, version,
		)
	}
	branch, ok := catalog.branch(language, version)
	if !ok {
		return "", gerror.Newf(
			`documentation for language %q version %q is not available`, language, version,
		)
	}
	return branch, nil
}

// parseDocBranches converts gf-site branch names into catalog entries. Unknown
// branches are ignored so new unrelated branches never break the command.
func parseDocBranches(branches []string) []docEntry {
	entries := make([]docEntry, 0, len(branches))
	for _, branch := range branches {
		branch = strings.TrimSpace(branch)
		switch branch {
		case docBranchFull:
			continue
		case "gh-pages-lite":
			entries = append(entries, docEntry{DocLanguageBoth, DocVersionLatestID, branch, builtinDocEntrySize(branch)})
			continue
		case "gh-pages-lite-zh":
			entries = append(entries, docEntry{DocLanguageZH, DocVersionLatestID, branch, builtinDocEntrySize(branch)})
			continue
		case "gh-pages-lite-en":
			entries = append(entries, docEntry{DocLanguageEN, DocVersionLatestID, branch, builtinDocEntrySize(branch)})
			continue
		}
		matches, err := gregex.MatchString(`^gh-pages-lite-(zh|en)-(\d+\.\d+\.x)$`, branch)
		if err != nil || len(matches) < 3 {
			continue
		}
		entries = append(entries, docEntry{
			Language: DocLanguage(matches[1]),
			Version:  matches[2],
			Branch:   branch,
			Size:     builtinDocEntrySize(branch),
		})
	}
	return entries
}

// builtinDocEntrySize returns the known size label of a built-in branch.
func builtinDocEntrySize(branch string) string {
	for _, entry := range builtinDocEntries {
		if entry.Branch == branch {
			return entry.Size
		}
	}
	return ""
}

// fetchDocCatalog loads the documentation catalog from GitHub, falling back to
// `git ls-remote` and finally to the built-in catalog.
func fetchDocCatalog(ctx context.Context) (docCatalog, DocCatalogSource) {
	if branches, err := docCatalogViaAPI(ctx); err == nil {
		if catalog := newDocCatalog(parseDocBranches(branches)); len(catalog.entries) > 0 {
			return catalog, DocCatalogSourceAPI
		}
	}
	if branches, err := docCatalogViaGit(ctx); err == nil {
		if catalog := newDocCatalog(parseDocBranches(branches)); len(catalog.entries) > 0 {
			return catalog, DocCatalogSourceGit
		}
	}
	return newDocCatalog(builtinDocEntries), DocCatalogSourceBuiltin
}

// fetchDocBranchesViaAPI lists documentation branches through the GitHub REST
// API. GITHUB_TOKEN or GH_TOKEN raises the anonymous rate limit when present.
func fetchDocBranchesViaAPI(ctx context.Context) (branches []string, err error) {
	requestCtx, cancel := context.WithTimeout(ctx, docAPITimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, docAPIBranchesURL, nil)
	if err != nil {
		return nil, gerror.Wrap(err, "create GitHub branch request")
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "gf-cli")
	if token := docGitHubToken(); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := docCatalogHTTPClient.Do(request)
	if err != nil {
		return nil, gerror.Wrap(err, "query GitHub branches")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, gerror.Newf("query GitHub branches failed with HTTP status %s", response.Status)
	}

	var items []struct {
		Name string `json:"name"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&items); err != nil {
		return nil, gerror.Wrap(err, "decode GitHub branch response")
	}
	branches = make([]string, 0, len(items))
	for _, item := range items {
		if item.Name != "" {
			branches = append(branches, item.Name)
		}
	}
	if len(branches) == 0 {
		return nil, gerror.New("GitHub branch response is empty")
	}
	return branches, nil
}

// docGitHubToken returns an optional GitHub token from the environment.
func docGitHubToken() string {
	if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
		return token
	}
	return strings.TrimSpace(os.Getenv("GH_TOKEN"))
}

// fetchDocBranchesViaGit lists documentation branches through `git ls-remote`,
// which has no API rate limit and works when the REST API is throttled.
func fetchDocBranchesViaGit(ctx context.Context) (branches []string, err error) {
	gitCtx, cancel := context.WithTimeout(ctx, docGitTimeout)
	defer cancel()

	output, err := gproc.ShellExec(gitCtx, "git ls-remote --heads "+docRepositoryGitURL)
	if err != nil {
		return nil, gerror.Wrap(err, "run git ls-remote")
	}
	const refPrefix = "refs/heads/"
	for _, line := range gstr.SplitAndTrim(output, "\n") {
		index := strings.Index(line, refPrefix)
		if index < 0 {
			continue
		}
		branches = append(branches, strings.TrimSpace(line[index+len(refPrefix):]))
	}
	if len(branches) == 0 {
		return nil, gerror.New("git ls-remote returned no branches")
	}
	return branches, nil
}

// renderDocList renders the catalog as an aligned text table.
func renderDocList(catalog docCatalog) (string, error) {
	var buffer bytes.Buffer
	writer := tabwriter.NewWriter(&buffer, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "LANGUAGE\tVERSION\tBRANCH\tEDITION\tSIZE"); err != nil {
		return "", gerror.Wrap(err, "render documentation list header")
	}
	for _, entry := range catalog.entries {
		version := entry.Version
		if version == DocVersionLatestID {
			version += "*"
		}
		size := entry.Size
		if size == "" {
			size = "-"
		}
		if _, err := fmt.Fprintf(
			writer, "%s\t%s\t%s\t%s\t%s\n",
			entry.Language, version, entry.Branch, DocEditionLite, size,
		); err != nil {
			return "", gerror.Wrap(err, "render documentation list row")
		}
	}
	if _, err := fmt.Fprintf(
		writer, "%s\t%s\t%s\t%s\t%s\n",
		DocLanguageBoth, "-", docBranchFull, DocEditionFull, "~1.7 GB",
	); err != nil {
		return "", gerror.Wrap(err, "render full documentation list row")
	}
	if err := writer.Flush(); err != nil {
		return "", gerror.Wrap(err, "flush documentation list")
	}
	return buffer.String(), nil
}

// docEditionSize returns the size label of a catalog entry, empty when unknown.
func docEditionSize(catalog docCatalog, language DocLanguage, version string) string {
	if entry, ok := catalog.entry(language, version); ok {
		return entry.Size
	}
	return ""
}
