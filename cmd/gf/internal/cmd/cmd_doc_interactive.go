// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the interactive `gf doc` wizard and its confirmation
// prompts. Every prompt degrades to a default value when stdin is not an
// interactive terminal, so test harnesses never spawn a TUI.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"

	"github.com/gogf/gf/v2/errors/gerror"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/utils"
)

const (
	// docVersionSelectHeight limits the visible rows of the version picker.
	docVersionSelectHeight = 12
	// docCustomProxyValue is the sentinel option value of a custom proxy.
	docCustomProxyValue = "__custom_proxy__"
	// docLocalDownloadValue is the sentinel option value of downloading again.
	docLocalDownloadValue = "__download__"
)

// errDocUserCancelled is returned when the user aborts an interactive prompt.
var errDocUserCancelled = gerror.New("cancelled by user")

var (
	// docPromptIsInteractive is replaceable for tests.
	docPromptIsInteractive = func() bool { return utils.IsInteractiveTerminal(os.Stdin) }
	// docRunForm is replaceable for tests.
	docRunForm = func(form *huh.Form) error { return form.Run() }
	// docProbeMirrorsForWizard is replaceable for tests.
	docProbeMirrorsForWizard = probeDocMirrors
)

// docCacheAction is the user choice when documentation already exists.
type docCacheAction int

const (
	// docCacheActionServe reuses the existing documentation and serves it.
	docCacheActionServe docCacheAction = iota
	// docCacheActionDownload removes the cache and downloads again.
	docCacheActionDownload
	// docCacheActionCancel aborts the command.
	docCacheActionCancel
)

// docWizardChoice is the result of the interactive documentation wizard.
type docWizardChoice struct {
	// Language is the selected documentation language.
	Language DocLanguage
	// Version is the selected documentation version identifier.
	Version string
	// Edition is the selected archive edition.
	Edition DocEdition
	// Proxy is the normalized download proxy prefix, empty for direct access.
	Proxy string
	// URL is the custom archive download URL, empty to use the official source.
	URL string
	// Serve reports whether to start a local HTTP server after downloading.
	Serve bool
}

// isDocInteractive reports whether the command should enter the wizard. Any
// explicit selection or --no-input keeps the command non-interactive.
func isDocInteractive(in cDocInput) bool {
	if in.NoInput {
		return false
	}
	if in.Lang != "" || in.Edition != "" || in.DocVersion != "" || in.Proxy != "" || in.Source != "" {
		return false
	}
	return utils.IsInteractiveTerminal(os.Stdin)
}

// docAbortKeyMap lets the user cancel a prompt with either Esc or Ctrl+C.
func docAbortKeyMap() *huh.KeyMap {
	keyMap := huh.NewDefaultKeyMap()
	keyMap.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"), key.WithHelp("esc", "cancel"))
	return keyMap
}

// runDocWizard runs the interactive wizard: language, version, edition, mirror
// connectivity, download source and whether to start a server.
func runDocWizard(
	ctx context.Context, catalog docCatalog, defaults docWizardChoice, projectVersion string,
) (choice docWizardChoice, err error) {
	choice = defaults
	if choice.Language == "" {
		choice.Language = DocLanguageZH
	}
	if choice.Version == "" {
		choice.Version = DocVersionLatestID
	}
	if choice.Edition == "" {
		choice.Edition = DocEditionLite
	}

	printDocWizardHeader(projectVersion)
	if err = promptDocLanguage(&choice); err != nil {
		return choice, err
	}
	if err = promptDocVersion(catalog, &choice, projectVersion); err != nil {
		return choice, err
	}
	if err = promptDocEdition(catalog, &choice); err != nil {
		return choice, err
	}

	branch, err := resolveDocBranch(catalog, choice.Language, choice.Edition, choice.Version)
	if err != nil {
		return choice, err
	}
	archiveURL := docArchiveBaseURL + branch + docArchiveSuffix
	mlog.Printf("Checking connectivity for %s ...", branch+docArchiveSuffix)
	probes := docProbeMirrorsForWizard(ctx, archiveURL, builtinDocMirrors)
	if _, err = fmt.Print(formatDocMirrorProbes(probes)); err != nil {
		return choice, gerror.Wrap(err, "print connectivity result")
	}
	if err = promptDocMirror(&choice, probes); err != nil {
		return choice, err
	}
	if err = promptDocServe(&choice); err != nil {
		return choice, err
	}
	return choice, nil
}

// printDocWizardHeader prints the project version context of the wizard.
func printDocWizardHeader(projectVersion string) {
	fmt.Println("GoFrame Docs")
	if projectVersion == "" {
		fmt.Println("Project version: not detected")
		return
	}
	fmt.Println("Project version:", projectVersion)
}

// promptDocLanguage asks for the documentation language.
func promptDocLanguage(choice *docWizardChoice) error {
	if !docPromptIsInteractive() {
		return nil
	}
	value := string(choice.Language)
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Documentation language").
			Options(
				huh.NewOption("Chinese (recommended)", string(DocLanguageZH)),
				huh.NewOption("English", string(DocLanguageEN)),
				huh.NewOption("Chinese + English", string(DocLanguageBoth)),
			).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	choice.Language = DocLanguage(value)
	return nil
}

// promptDocVersion asks for the documentation version. Languages with a single
// available version skip the prompt.
func promptDocVersion(
	catalog docCatalog, choice *docWizardChoice, projectVersion string,
) error {
	entries := catalog.versions(choice.Language)
	if _, ok := catalog.entry(choice.Language, choice.Version); !ok {
		choice.Version = DocVersionLatestID
	}
	if len(entries) <= 1 || !docPromptIsInteractive() {
		return nil
	}
	options := make([]huh.Option[string], 0, len(entries))
	for _, entry := range entries {
		options = append(options, huh.NewOption(
			docVersionOptionLabel(entry, projectVersion), entry.Version,
		))
	}
	value := choice.Version
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Documentation version").
			Options(options...).
			Height(docVersionSelectHeight).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	choice.Version = value
	return nil
}

// docVersionOptionLabel builds the label of one version option.
func docVersionOptionLabel(entry docEntry, projectVersion string) string {
	label := entry.Version
	if entry.Version == DocVersionLatestID {
		label += " (latest)"
	}
	if projectVersion != "" {
		if version, err := parseProjectDocVersion(projectVersion); err == nil && version == entry.Version {
			label += " (matches project)"
		}
	}
	if entry.Size != "" {
		label += ", " + entry.Size
	}
	return label
}

// promptDocEdition asks for the lite or full archive edition.
func promptDocEdition(catalog docCatalog, choice *docWizardChoice) error {
	if !docPromptIsInteractive() {
		return nil
	}
	liteLabel := "Lite (recommended)"
	if size := docEditionSize(catalog, choice.Language, choice.Version); size != "" {
		liteLabel = fmt.Sprintf("Lite (recommended, %s)", size)
	}
	value := string(choice.Edition)
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Download edition").
			Options(
				huh.NewOption(liteLabel, string(DocEditionLite)),
				huh.NewOption("Full (~1.7 GB, compatibility only)", string(DocEditionFull)),
			).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	choice.Edition = DocEdition(value)
	return nil
}

// promptDocMirror asks for the download source from the probes that passed the
// connectivity check.
func promptDocMirror(choice *docWizardChoice, probes []DocMirrorProbe) error {
	reachable := reachableDocMirrors(probes)
	if len(reachable) == 0 {
		mlog.Print("Warning: no download source passed the connectivity check.")
		return promptCustomDocProxy(choice)
	}
	if !docPromptIsInteractive() {
		choice.Proxy = reachable[0].Prefix
		return nil
	}
	options := make([]huh.Option[string], 0, len(reachable)+1)
	for _, probe := range reachable {
		options = append(options, huh.NewOption(docMirrorOptionLabel(probe), probe.Prefix))
	}
	options = append(options, huh.NewOption("Custom proxy...", docCustomProxyValue))
	value := reachable[0].Prefix
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Download source").
			Options(options...).
			Height(docVersionSelectHeight).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	if value == docCustomProxyValue {
		return promptCustomDocProxy(choice)
	}
	choice.Proxy = value
	return nil
}

// docMirrorOptionLabel builds the label of one download source option.
func docMirrorOptionLabel(probe DocMirrorProbe) string {
	kind := "third-party"
	if probe.Official {
		kind = "official"
	}
	return fmt.Sprintf("%s (%s, %.2fs)", probe.Name, kind, probe.Latency.Seconds())
}

// promptCustomDocProxy asks for a custom proxy prefix. An empty value means
// direct GitHub access.
func promptCustomDocProxy(choice *docWizardChoice) error {
	if !docPromptIsInteractive() {
		return nil
	}
	var value string
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("Proxy prefix (leave empty for direct GitHub)").
			Placeholder("https://gh-proxy.com/").
			Validate(func(input string) error {
				_, validateErr := normalizeDocProxy(input)
				return validateErr
			}).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	proxy, err := normalizeDocProxy(value)
	if err != nil {
		return err
	}
	choice.Proxy = proxy
	return nil
}

// promptDocServe asks whether to start a local documentation server.
func promptDocServe(choice *docWizardChoice) error {
	if !docPromptIsInteractive() {
		return nil
	}
	value := choice.Serve
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Start a local documentation server after download?").
			Affirmative("Yes").
			Negative("No").
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docPromptError(err)
	}
	choice.Serve = value
	return nil
}

// promptDocCacheAction asks what to do when documentation already exists.
func promptDocCacheAction() (docCacheAction, error) {
	if !docPromptIsInteractive() {
		return docCacheActionServe, nil
	}
	value := "serve"
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Documentation already exists").
			Options(
				huh.NewOption("Serve now", "serve"),
				huh.NewOption("Download again", "download"),
				huh.NewOption("Cancel", "cancel"),
			).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return docCacheActionCancel, docPromptError(err)
	}
	switch strings.TrimSpace(value) {
	case "download":
		return docCacheActionDownload, nil
	case "cancel":
		return docCacheActionCancel, nil
	default:
		return docCacheActionServe, nil
	}
}

// promptDocLocalDocs asks which local documentation to use, or whether to
// download or update documentation instead.
func promptDocLocalDocs(docs []localDoc) (selected localDoc, download bool, err error) {
	if len(docs) == 0 {
		return localDoc{}, true, nil
	}
	if !docPromptIsInteractive() {
		return docs[0], false, nil
	}
	value := docs[0].DocDir
	options := make([]huh.Option[string], 0, len(docs)+1)
	for _, doc := range docs {
		options = append(options, huh.NewOption(docLocalLabel(doc), doc.DocDir))
	}
	options = append(options, huh.NewOption(
		"Download or update documentation...", docLocalDownloadValue,
	))
	err = docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Use existing local documentation?").
			Options(options...).
			Height(docVersionSelectHeight).
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return localDoc{}, false, docPromptError(err)
	}
	if value == docLocalDownloadValue {
		return localDoc{}, true, nil
	}
	for _, doc := range docs {
		if doc.DocDir == value {
			return doc, false, nil
		}
	}
	return docs[0], false, nil
}

// docLocalLabel builds the display label of one local documentation copy.
func docLocalLabel(doc localDoc) string {
	version := doc.Version
	if version == "" {
		version = "all versions"
	}
	return fmt.Sprintf(
		"%s %s (%s)", docLanguageLabel(doc.Language), version, doc.Edition,
	)
}

// promptDocRetryDownload asks whether to download a corrupted archive again.
func promptDocRetryDownload() (bool, error) {
	if !docPromptIsInteractive() {
		return false, nil
	}
	value := true
	err := docRunForm(huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Download the documentation archive again?").
			Affirmative("Retry").
			Negative("Cancel").
			Value(&value),
	)).
		WithInput(os.Stdin).
		WithOutput(os.Stdout).
		WithKeyMap(docAbortKeyMap()))
	if err != nil {
		return false, docPromptError(err)
	}
	return value, nil
}

// docPromptError maps a huh abort into the command cancellation error.
func docPromptError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return errDocUserCancelled
	}
	return gerror.Wrap(err, "run interactive prompt")
}
