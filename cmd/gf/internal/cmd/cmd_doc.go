// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the `gf doc` command entry and its orchestration.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

const (
	// GitName is the documentation repository name.
	GitName = "gf-site"
)

var (
	// Doc is the `gf doc` command.
	Doc = cDoc{}
	// docIsInteractive is replaceable for tests.
	docIsInteractive = isDocInteractive
)

type cDoc struct {
	g.Meta `name:"doc" brief:"download https://pages.goframe.org/ documentation with an interactive wizard"`
}

type cDocInput struct {
	g.Meta     `name:"doc" config:"gfcli.doc"`
	Path       string `short:"p" name:"path"        brief:"download docs directory path, default is \"%temp%/goframe\""`
	Port       int    `short:"o" name:"port"        brief:"http server port, default is 8080" d:"8080"`
	Update     bool   `short:"u" name:"update"      brief:"clean the current branch cache and update docs"          orphan:"true"`
	Clean      bool   `short:"c" name:"clean"       brief:"clean the whole docs cache"                               orphan:"true"`
	Proxy      string `short:"x" name:"proxy"       brief:"download proxy prefix, such as https://gh-proxy.com/;https://ghfast.top/"`
	Source     string `short:"s" name:"source"      brief:"custom docs archive URL ending with .zip; skips remote catalog and mirrors"`
	Lang       string `short:"l" name:"lang"        brief:"docs language: zh, en, both (default zh)"`
	Edition    string `short:"e" name:"edition"     brief:"docs edition: lite, full (default lite)"`
	DocVersion string `short:"V" name:"doc-version" brief:"docs version: auto, latest, 2.9.x, ... (default auto)"`
	List       bool   `short:"L" name:"list"        brief:"list available docs and exit"                             orphan:"true"`
	NoServe    bool   `name:"no-serve"  brief:"download docs only, do not start an HTTP server"                      orphan:"true"`
	NoInput    bool   `name:"no-input"  brief:"disable interactive prompts"                                          orphan:"true"`
}

type cDocOutput struct{}

func (c cDoc) Index(ctx context.Context, in cDocInput) (out *cDocOutput, err error) {
	out = &cDocOutput{}
	if in.Clean {
		baseDir := docBaseDir(in.Path)
		mlog.Print("Directory where the document is downloaded:", baseDir)
		mlog.Print("Cleaning document directory")
		if err = (&DocSetting{BaseDir: baseDir}).Clean(); err != nil {
			return nil, err
		}
		return out, nil
	}

	source, err := normalizeDocSource(in.Source)
	if err != nil {
		return nil, err
	}
	if in.List && source != "" {
		return nil, gerror.New("--list cannot be used with --source")
	}
	proxy, err := normalizeDocProxy(in.Proxy)
	if err != nil {
		return nil, err
	}
	if source != "" && proxy != "" {
		return nil, gerror.New("--source and --proxy cannot be used together")
	}

	// Check local documentation before any network request, so that already
	// downloaded copies can be reused directly. --list and --update always run
	// the full flow.
	interactive := docIsInteractive(in)
	if !in.List && !in.Update {
		if interactive {
			localDocs, scanErr := scanLocalDocs(docBaseDir(in.Path))
			if scanErr != nil {
				mlog.Print("Failed to scan local documentation:", scanErr)
			} else if len(localDocs) > 0 {
				list, renderErr := renderLocalDocs(localDocs)
				if renderErr != nil {
					return nil, renderErr
				}
				if _, printErr := fmt.Print(list); printErr != nil {
					return nil, gerror.Wrap(printErr, "print local documentation list")
				}
				selected, download, promptErr := promptDocLocalDocs(localDocs)
				if errors.Is(promptErr, errDocUserCancelled) {
					mlog.Print("Cancelled.")
					return out, nil
				}
				if promptErr != nil {
					return nil, promptErr
				}
				if !download {
					mlog.Print("Using local documentation:", selected.DocDir)
					if in.NoServe {
						return out, nil
					}
					return out, serveDocDir(selected.DocDir, in.Port)
				}
			}
		} else if setting, cachedChoice, ok := existingDocSetting(in, proxy, source); ok {
			printDocDownloadSummary(setting, cachedChoice, "")
			mlog.Print("Documentation already exists, no need to download.")
			if !cachedChoice.Serve {
				return out, nil
			}
			return out, serveDocDir(setting.DocDir, in.Port)
		}
	}

	var catalog docCatalog
	if source != "" && !in.List {
		// A custom archive URL is usually used on restricted networks, so the
		// remote branch list is not queried. The built-in catalog is only used
		// to resolve the language/version cache directory.
		catalog = newDocCatalog(builtinDocEntries)
		mlog.Print("Using the custom download URL, skipping remote documentation list.")
	} else {
		var catalogSource DocCatalogSource
		catalog, catalogSource = fetchDocCatalog(ctx)
		if catalogSource == DocCatalogSourceBuiltin {
			mlog.Print("Failed to query remote documentation list, using built-in catalog.")
		} else {
			mlog.Print("Documentation catalog source:", string(catalogSource))
		}
	}
	if in.List {
		list, listErr := renderDocList(catalog)
		if listErr != nil {
			return nil, listErr
		}
		if _, listErr = fmt.Print(list); listErr != nil {
			return nil, gerror.Wrap(listErr, "print documentation list")
		}
		return out, nil
	}

	language, err := parseDocLanguage(in.Lang)
	if err != nil {
		return nil, err
	}
	edition, err := parseDocEdition(in.Edition)
	if err != nil {
		return nil, err
	}
	projectVersion, projectErr := projectGoFrameVersion()
	if projectErr != nil {
		mlog.Print("GoFrame version not detected in go.mod, using latest docs.")
	}
	version, notice, err := resolveDocVersion(catalog, language, in.DocVersion, projectVersion)
	if err != nil {
		return nil, err
	}
	if notice != "" {
		mlog.Print(notice)
	}

	choice := docWizardChoice{
		Language: language,
		Version:  version,
		Edition:  edition,
		Proxy:    proxy,
		URL:      source,
		Serve:    !in.NoServe,
	}
	if interactive {
		choice, err = runDocWizard(ctx, catalog, choice, projectVersion)
		if errors.Is(err, errDocUserCancelled) {
			mlog.Print("Cancelled.")
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	} else if choice.Edition == DocEditionFull && (in.Lang != "" || in.DocVersion != "") {
		mlog.Print("The full edition ignores --lang and --doc-version.")
	}

	branch, err := resolveDocBranch(catalog, choice.Language, choice.Edition, choice.Version)
	if err != nil {
		return nil, err
	}
	setting := NewDocSetting(in, docResolved{
		Language: choice.Language,
		Edition:  choice.Edition,
		Version:  choice.Version,
		Branch:   branch,
		Proxy:    choice.Proxy,
		URL:      choice.URL,
	})
	printDocDownloadSummary(setting, choice, docEditionSize(catalog, choice.Language, choice.Version))

	if setting.DocsReady() && interactive {
		action, promptErr := promptDocCacheAction()
		if errors.Is(promptErr, errDocUserCancelled) {
			mlog.Print("Cancelled.")
			return out, nil
		}
		if promptErr != nil {
			return nil, promptErr
		}
		switch action {
		case docCacheActionCancel:
			mlog.Print("Cancelled.")
			return out, nil
		case docCacheActionDownload:
			if err = setting.CleanBranch(); err != nil {
				return nil, err
			}
		}
	}
	if in.Update {
		if err = setting.CleanBranch(); err != nil {
			return nil, err
		}
	}
	if err = setting.Ensure(ctx, interactive); err != nil {
		return nil, err
	}
	if !choice.Serve {
		return out, nil
	}
	if err = serveDocDir(setting.DocDir, in.Port); err != nil {
		return nil, err
	}
	return out, nil
}

// printDocDownloadSummary prints the resolved download selection.
func printDocDownloadSummary(setting *DocSetting, choice docWizardChoice, size string) {
	mlog.Print("Documentation download:")
	if choice.Edition != DocEditionFull {
		mlog.Print("  Language:", docLanguageLabel(choice.Language))
		mlog.Print("  Version:", choice.Version)
	}
	mlog.Print("  Edition:", choice.Edition)
	mlog.Print("  Branch:", setting.Branch)
	if choice.URL != "" {
		mlog.Print("  Source:", choice.URL)
	} else {
		mlog.Print("  Source:", docMirrorLabel(choice.Proxy))
	}
	if choice.URL == "" && choice.Edition != DocEditionFull && size != "" {
		mlog.Print("  Size:", size)
	}
	mlog.Print("  Directory:", setting.DocDir)
}

// docLanguageLabel returns the display name of a documentation language.
func docLanguageLabel(language DocLanguage) string {
	switch language {
	case DocLanguageZH:
		return "Chinese"
	case DocLanguageEN:
		return "English"
	case DocLanguageBoth:
		return "Chinese + English"
	default:
		return string(language)
	}
}

// newDocServer builds the local documentation HTTP server.
func newDocServer(dir string, port int) (*http.Server, error) {
	handler, err := newDocFileHandler(dir)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	return &http.Server{
		Addr:              fmt.Sprintf("127.0.0.1:%d", port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}, nil
}

// newDocFileHandler serves the documentation directory and resolves the clean
// URLs used by the static site, for example "/docs/cli" to "docs/cli.html".
// The page index is built once from the local directory, so request paths are
// only matched against known pages instead of being joined into file paths.
func newDocFileHandler(dir string) (http.Handler, error) {
	pages, err := docHTMLPages(dir)
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPath := strings.TrimSuffix(r.URL.Path, "/")
		if _, ok := pages[requestPath]; ok {
			cleanRequest := r.Clone(r.Context())
			cleanRequest.URL.Path = requestPath + ".html"
			cleanRequest.URL.RawPath = ""
			fileServer.ServeHTTP(w, cleanRequest)
			return
		}
		fileServer.ServeHTTP(w, r)
	}), nil
}

// docHTMLPages indexes the clean URL paths of all html pages under dir.
func docHTMLPages(dir string) (map[string]struct{}, error) {
	files, err := gfile.ScanDirFile(dir, "*.html", true)
	if err != nil {
		return nil, gerror.Wrapf(err, "scan documentation directory %s", dir)
	}
	pages := make(map[string]struct{}, len(files))
	for _, file := range files {
		relativePath, relErr := filepath.Rel(dir, file)
		if relErr != nil {
			return nil, gerror.Wrapf(relErr, "resolve documentation file %s", file)
		}
		pages["/"+strings.TrimSuffix(filepath.ToSlash(relativePath), ".html")] = struct{}{}
	}
	return pages, nil
}

// serveDocDir starts a local HTTP server for the extracted documentation.
func serveDocDir(dir string, port int) error {
	server, err := newDocServer(dir, port)
	if err != nil {
		return err
	}
	mlog.Printf("Access address http://127.0.0.1:%d in %s", port, dir)
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return gerror.Wrapf(err, "serve documentation on port %d", port)
	}
	return nil
}
