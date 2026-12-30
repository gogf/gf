// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gfsnotify"
	"github.com/gogf/gf/v2/os/gproc"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/os/gtimer"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
)

var Run = cRun{}

type cRun struct {
	g.Meta `name:"run" usage:"{cRunUsage}" brief:"{cRunBrief}" eg:"{cRunEg}" dc:"{cRunDc}"`
}

type watchPath struct {
	Path      string
	Recursive bool
}

type cRunApp struct {
	File           string   // Go run file name.
	Path           string   // Directory storing built binary.
	Options        string   // Extra "go run" options.
	Args           string   // Custom arguments.
	WatchPaths     []string // Watch paths for live reload.
	IgnorePatterns []string // Custom ignore patterns.
}

const (
	cRunUsage = `gf run FILE [OPTION]`
	cRunBrief = `running go codes with hot-compiled-like feature`
	cRunEg    = `
gf run main.go
gf run main.go --args "server -p 8080"
gf run main.go -mod=vendor
gf run main.go -w internal,api
gf run main.go -i ".git,node_modules"
`
	cRunDc = `
The "run" command is used for running go codes with hot-compiled-like feature,
which compiles and runs the go codes asynchronously when codes change.
`
	cRunFileBrief          = `building file path.`
	cRunPathBrief          = `output directory path for built binary file. it's "./" in default`
	cRunExtraBrief         = `the same options as "go run"/"go build" except some options as follows defined`
	cRunArgsBrief          = `custom arguments for your process`
	cRunWatchPathsBrief    = `watch additional paths for live reload, separated by ",". i.e. "internal,api"`
	cRunIgnorePatternBrief = `custom ignore patterns for watch, separated by ",". i.e. ".git,node_modules". default patterns: node_modules, vendor, .*, _*. Glob syntax: "*" matches any chars, "?" matches single char, "[abc]" matches char class. Note: patterns match directory names only, not paths`
)

var process *gproc.Process

func init() {
	gtag.Sets(g.MapStrStr{
		`cRunUsage`:              cRunUsage,
		`cRunBrief`:              cRunBrief,
		`cRunEg`:                 cRunEg,
		`cRunDc`:                 cRunDc,
		`cRunFileBrief`:          cRunFileBrief,
		`cRunPathBrief`:          cRunPathBrief,
		`cRunExtraBrief`:         cRunExtraBrief,
		`cRunArgsBrief`:          cRunArgsBrief,
		`cRunWatchPathsBrief`:    cRunWatchPathsBrief,
		`cRunIgnorePatternBrief`: cRunIgnorePatternBrief,
	})
}

type (
	cRunInput struct {
		g.Meta         `name:"run" config:"gfcli.run"`
		File           string   `name:"FILE"           arg:"true" brief:"{cRunFileBrief}" v:"required"`
		Path           string   `name:"path"           short:"p"  brief:"{cRunPathBrief}" d:"./"`
		Extra          string   `name:"extra"          short:"e"  brief:"{cRunExtraBrief}"`
		Args           string   `name:"args"           short:"a"  brief:"{cRunArgsBrief}"`
		WatchPaths     []string `name:"watchPaths"     short:"w"  brief:"{cRunWatchPathsBrief}"`
		IgnorePatterns []string `name:"ignorePatterns" short:"i"  brief:"{cRunIgnorePatternBrief}"`
	}
	cRunOutput struct{}
)

func (c cRun) Index(ctx context.Context, in cRunInput) (out *cRunOutput, err error) {
	if !gfile.Exists(in.File) {
		mlog.Fatalf(`given file "%s" not found`, in.File)
	}
	if !gfile.IsFile(in.File) {
		mlog.Fatalf(`given "%s" is not a file`, in.File)
	}
	// Necessary check.
	if gproc.SearchBinary("go") == "" {
		mlog.Fatalf(`command "go" not found in your environment, please install golang first to proceed this command`)
	}

	// Parse comma-separated values in WatchPaths
	if len(in.WatchPaths) > 0 {
		in.WatchPaths = parseCommaSeparatedArgs(in.WatchPaths)
		mlog.Printf("watchPaths: %v", in.WatchPaths)
	}

	// Parse comma-separated values in IgnorePatterns
	if len(in.IgnorePatterns) > 0 {
		in.IgnorePatterns = parseCommaSeparatedArgs(in.IgnorePatterns)
		mlog.Printf("ignorePatterns: %v", in.IgnorePatterns)
	}

	app := &cRunApp{
		File:           in.File,
		Path:           filepath.FromSlash(in.Path),
		Options:        in.Extra,
		Args:           in.Args,
		WatchPaths:     in.WatchPaths,
		IgnorePatterns: in.IgnorePatterns,
	}
	dirty := gtype.NewBool()

	outputPath := app.genOutputPath()
	callbackFunc := func(event *gfsnotify.Event) {
		if !event.IsWrite() && !event.IsCreate() && !event.IsRemove() && !event.IsRename() {
			return
		}

		// Check if the file extension is 'go'.
		if gfile.ExtName(event.Path) != "go" {
			return
		}

		// Variable `dirty` is used for running the changes only one in one second.
		if !dirty.Cas(false, true) {
			return
		}

		// With some delay in case of multiple code changes in very short interval.
		gtimer.SetTimeout(ctx, 1500*gtime.MS, func(ctx context.Context) {
			defer dirty.Set(false)
			mlog.Printf(`watched file changes: %s`, event.String())
			app.Run(ctx, outputPath)
		})
	}

	// Get directories to watch (recursive or non-recursive monitoring).
	watchPaths := app.getWatchPaths()
	for _, wp := range watchPaths {
		option := gfsnotify.WatchOption{NoRecursive: !wp.Recursive}
		_, err = gfsnotify.Add(wp.Path, callbackFunc, option)
		if err != nil {
			mlog.Fatal(err)
		}
	}

	go app.Run(ctx, outputPath)

	gproc.AddSigHandlerShutdown(func(sig os.Signal) {
		app.End(ctx, sig, outputPath)
		os.Exit(0)
	})
	gproc.Listen()

	select {}
}

func (app *cRunApp) Run(ctx context.Context, outputPath string) {
	// Rebuild and run the codes.
	mlog.Printf("build: %s", app.File)

	// In case of `pipe: too many open files` error.
	// Build the app.
	buildCommand := fmt.Sprintf(
		`go build -o %s %s %s`,
		outputPath,
		app.Options,
		app.File,
	)
	mlog.Print(buildCommand)
	result, err := gproc.ShellExec(ctx, buildCommand)
	if err != nil {
		mlog.Printf("build error: \n%s%s", result, err.Error())
		return
	}
	// Kill the old process if build successfully.
	if process != nil {
		if err := process.Kill(); err != nil {
			mlog.Debugf("kill process error: %s", err.Error())
		}
	}
	// Run the binary file.
	runCommand := fmt.Sprintf(`%s %s`, outputPath, app.Args)
	mlog.Print(runCommand)
	if runtime.GOOS == "windows" {
		// Special handling for windows platform.
		// DO NOT USE "cmd /c" command.
		process = gproc.NewProcess(outputPath, strings.Fields(app.Args))
	} else {
		process = gproc.NewProcessCmd(runCommand, nil)
	}
	if pid, err := process.Start(ctx); err != nil {
		mlog.Printf("build running error: %s", err.Error())
	} else {
		mlog.Printf("build running pid: %d", pid)
	}
}

func (app *cRunApp) End(ctx context.Context, sig os.Signal, outputPath string) {
	// Delete the binary file.
	// firstly, kill the process.
	if process != nil {
		if sig != nil && runtime.GOOS != "windows" {
			if err := process.Signal(sig); err != nil {
				mlog.Debugf("send signal to process error: %s", err.Error())
				if err := process.Kill(); err != nil {
					mlog.Debugf("kill process error: %s", err.Error())
				}
			} else {
				waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				done := make(chan error, 1)
				go func() {
					select {
					case <-waitCtx.Done():
						done <- waitCtx.Err()
					case done <- process.Wait():
					}
				}()
				err := <-done
				if err != nil {
					mlog.Debugf("process wait error: %s", err.Error())
					if err := process.Kill(); err != nil {
						mlog.Debugf("kill process error: %s", err.Error())
					}
				} else {
					mlog.Debug("process exited gracefully")
				}
			}
		} else {
			if err := process.Kill(); err != nil {
				mlog.Debugf("kill process error: %s", err.Error())
			}
		}
	}
	if err := gfile.RemoveFile(outputPath); err != nil {
		mlog.Printf("delete binary file error: %s", err.Error())
	} else {
		mlog.Printf("deleted binary file: %s", outputPath)
	}
}

func (app *cRunApp) genOutputPath() (outputPath string) {
	outputPath = gfile.Join(app.Path, gfile.Name(app.File))
	if runtime.GOOS == "windows" {
		outputPath += ".exe"
		if gfile.Exists(outputPath) {
			renamePath := outputPath + "~"
			if err := gfile.Rename(outputPath, renamePath); err != nil {
				mlog.Print(err)
			}
			// Clean up the renamed old binary file
			defer func() {
				if gfile.Exists(renamePath) {
					_ = gfile.Remove(renamePath)
				}
			}()
		}
	}
	return filepath.FromSlash(outputPath)
}

// getWatchPaths uses DFS to find the minimal set of directories to watch.
// Rule: if a directory and all its descendants have no ignored subdirectories, watch it;
// otherwise, recurse into valid children and watch the current directory non-recursively.
func (app *cRunApp) getWatchPaths() []watchPath {
	roots := []string{"."}
	if len(app.WatchPaths) > 0 {
		roots = app.WatchPaths
	}

	// Use custom ignore patterns if provided, otherwise use default.
	ignorePatterns := defaultIgnorePatterns
	if len(app.IgnorePatterns) > 0 {
		ignorePatterns = app.IgnorePatterns
	}

	var watchPaths []watchPath

	for _, root := range roots {
		absRoot := gfile.RealPath(root)
		if absRoot == "" {
			mlog.Printf("watch path '%s' not found, skipping", root)
			continue
		}
		if isIgnoredDirName(absRoot, ignorePatterns) {
			continue
		}
		app.collectWatchPaths(absRoot, ignorePatterns, &watchPaths, nil)
	}

	if len(watchPaths) == 0 {
		mlog.Printf("no directories to watch, using current directory")
		if absCur := gfile.RealPath("."); absCur != "" {
			return []watchPath{{Path: absCur, Recursive: true}}
		}
		return []watchPath{{Path: ".", Recursive: true}}
	}

	mlog.Printf("watching %d paths", len(watchPaths))
	for _, wp := range watchPaths {
		recursiveStr := "recursive"
		if !wp.Recursive {
			recursiveStr = "non-recursive"
		}
		mlog.Debugf("  - %s (%s)", wp.Path, recursiveStr)
	}
	return watchPaths
}

// collectWatchPaths performs a DFS traversal to collect the minimal set of directories to watch.
// Returns true if the directory or any of its descendants contains ignored directories.
// Rule: if a directory has no ignored descendants at any depth, watch it recursively;
// otherwise, watch it non-recursively and recurse into valid children.
// The parameter `ancestors` stores the file infos of all ancestor directories of `dir`,
// which is used to skip directories aliasing one of their ancestors.
func (app *cRunApp) collectWatchPaths(dir string, ignorePatterns []string, watchPaths *[]watchPath, ancestors []os.FileInfo) bool {
	entries, err := gfile.ScanDir(dir, "*", false)
	if err != nil {
		mlog.Printf("scan directory '%s' error: %s", dir, err.Error())
		// If we can't scan the directory, add it to watch list as fallback
		*watchPaths = append(*watchPaths, watchPath{Path: dir, Recursive: true})
		return false
	}

	// The child directories of current directory use this ancestor chain for cycle detection.
	childAncestors := ancestors
	if dirInfo, statErr := os.Stat(dir); statErr == nil {
		childAncestors = append(ancestors[:len(ancestors):len(ancestors)], dirInfo)
	}

	// First pass: identify valid subdirectories and check for directly ignored children
	var validSubDirs []string
	hasIgnoredChild := false
	for _, entry := range entries {
		entryInfo, statErr := os.Stat(entry)
		if statErr != nil || !entryInfo.IsDir() {
			continue
		}
		if isIgnoredDirName(entry, ignorePatterns) {
			hasIgnoredChild = true
			continue
		}
		// Directories aliasing one of their ancestors must be skipped to avoid infinite
		// recursion while scanning, for example: a directory named "..." on Windows
		// (trailing dots are trimmed by the system), or a symbolic link/junction pointing
		// to a parent directory.
		if dirAliasesAncestor(entryInfo, childAncestors) {
			hasIgnoredChild = true
			continue
		}
		validSubDirs = append(validSubDirs, entry)
	}

	// If already has ignored child, we know this dir needs non-recursive watch
	if hasIgnoredChild {
		*watchPaths = append(*watchPaths, watchPath{Path: dir, Recursive: false})
		for _, subDir := range validSubDirs {
			app.collectWatchPaths(subDir, ignorePatterns, watchPaths, childAncestors)
		}
		return true
	}

	// No ignored children, but need to check descendants recursively
	// Collect results from all subdirectories first
	subResults := make([]bool, len(validSubDirs))
	subWatchPaths := make([][]watchPath, len(validSubDirs))
	hasIgnoredDescendant := false

	for i, subDir := range validSubDirs {
		var subPaths []watchPath
		subResults[i] = app.collectWatchPaths(subDir, ignorePatterns, &subPaths, childAncestors)
		subWatchPaths[i] = subPaths
		if subResults[i] {
			hasIgnoredDescendant = true
		}
	}

	if !hasIgnoredDescendant {
		// No ignored descendants at any depth, watch this directory recursively
		*watchPaths = append(*watchPaths, watchPath{Path: dir, Recursive: true})
		return false
	}

	// Has ignored descendants, watch current directory non-recursively
	// and add all collected subdirectory watch paths
	*watchPaths = append(*watchPaths, watchPath{Path: dir, Recursive: false})
	for _, subPaths := range subWatchPaths {
		*watchPaths = append(*watchPaths, subPaths...)
	}
	return true
}

// defaultIgnorePatterns contains glob patterns for directory names that should be ignored when watching.
// These directories typically contain third-party code or non-source files.
// Supported glob syntax (filepath.Match):
//   - "*" matches any sequence of non-separator characters
//   - "?" matches any single non-separator character
//   - "[abc]" matches any character in the bracket
//   - "[a-z]" matches any character in the range
//   - "[^abc]" or "[!abc]" matches any character not in the bracket
//
// Note: patterns match directory base names only, not full paths (no "/" or path separators allowed).
var defaultIgnorePatterns = []string{
	"node_modules",
	"vendor",
	".*", // All hidden directories (covers .git, .svn, .hg, .idea, .vscode, etc.)
	"_*", // Directories starting with underscore
}

// isIgnoredDirName checks if a directory name matches any ignored pattern.
// It accepts either a full path or just the directory name, but only matches against the base name.
// Note: patterns should not contain "/" as they only match directory names, not paths.
func isIgnoredDirName(name string, ignorePatterns []string) bool {
	baseName := gfile.Basename(name)
	for _, pattern := range ignorePatterns {
		if matched, _ := filepath.Match(pattern, baseName); matched {
			return true
		}
	}
	return false
}

// dirAliasesAncestor checks whether the given directory is the same directory as one of
// the given ancestors.
// A directory entry may be an alias of one of its ancestors, for example:
//  1. A directory physically named "..." on Windows: the system trims trailing dots of a
//     path component, so "C:\dir\..." actually resolves to "C:\dir".
//  2. A symbolic link or junction pointing to a parent directory.
//
// Recursively scanning such a directory results in infinite recursion, so it must be skipped.
// The parameter `info` is the file info of the directory, which is stated once by the caller
// and reused for both the directory check and the ancestor comparison.
func dirAliasesAncestor(info os.FileInfo, ancestors []os.FileInfo) bool {
	for _, ancestor := range ancestors {
		if os.SameFile(info, ancestor) {
			return true
		}
	}
	return false
}

// parseCommaSeparatedArgs parses command line arguments that may contain comma-separated values.
// It handles both single argument with commas (e.g., "a,b,c") and multiple arguments.
func parseCommaSeparatedArgs(args []string) []string {
	var result []string
	for _, arg := range args {
		parts := strings.Split(arg, ",")
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				result = append(result, trimmed)
			}
		}
	}
	return result
}
