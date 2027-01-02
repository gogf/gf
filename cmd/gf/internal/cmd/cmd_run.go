// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gfsnotify"
	"github.com/gogf/gf/v2/os/gproc"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/os/gtimer"
	"github.com/gogf/gf/v2/util/gtag"

	"github.com/gogf/gf/cmd/gf/v2/internal/runstate"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/cmdline"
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
	File           string            // Go run file name.
	Path           string            // Directory storing built binary.
	Options        string            // Extra "go run" options.
	Args           string            // Custom arguments.
	WatchPaths     []string          // Watch paths for live reload.
	IgnorePatterns []string          // Custom ignore patterns.
	WorkspaceRoot  string            // WorkspaceRoot is the canonical project root.
	State          *runstate.Manager // State stores structured runtime state.
	Control        bool              // Control enables the local loopback control endpoint.

	processMu        sync.Mutex                                                                                                       // processMu protects process, generation, exitedGeneration and stopping.
	process          runProcess                                                                                                       // process is the current application process.
	generation       uint64                                                                                                           // generation identifies the active process start.
	exitedGeneration uint64                                                                                                           // exitedGeneration records the last generation whose exit was observed.
	stopping         bool                                                                                                             // stopping reports whether the session is shutting down.
	stopOnce         sync.Once                                                                                                        // stopOnce ensures shutdown cleanup runs once.
	buildMu          sync.Mutex                                                                                                       // buildMu serializes rebuilds with shutdown.
	outputPath       string                                                                                                           // outputPath is the built binary path.
	controlServer    *runstate.ControlServer                                                                                          // controlServer is the optional local control endpoint.
	lock             *runstate.Lock                                                                                                   // lock is the workspace single-instance lock.
	cancel           context.CancelFunc                                                                                               // cancel stops pending timers and builds on shutdown.
	stopCh           chan struct{}                                                                                                    // stopCh is closed when the run session stops.
	buildFunc        func(ctx context.Context, outputPath string) (runstate.BuildResult, error)                                       // buildFunc overrides go build in tests.
	startFunc        func(ctx context.Context, binary string, args []string, callbacks runstate.ProcessCallbacks) (runProcess, error) // startFunc overrides process startup in tests.
}

// runProcess is the subset of a managed application process used by the run loop.
type runProcess interface {
	PID() int
	Done() <-chan struct{}
	Wait() (int, error)
	Terminate(ctx context.Context, grace time.Duration) error
	Kill() error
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
Application stdin is closed and application stdout/stderr are streamed through pipes
(not a TTY) to the terminal and the run log buffer; build failures keep the previous
application process running and are reported in run status.
With --control, a loopback-only control endpoint guarded by a random bearer token
is published in a discovery file under the system temp directory (mode 0600) for
structured status, logs and stop requests; it does not isolate other processes
running as the same OS user, and a crashed session may leave a stale discovery
file that is overwritten by a later session.
`
	cRunFileBrief          = `building file path.`
	cRunPathBrief          = `output directory path for built binary file. it's "./" in default`
	cRunExtraBrief         = `the same options as "go run"/"go build" except some options as follows defined`
	cRunArgsBrief          = `custom arguments for your process`
	cRunWatchPathsBrief    = `watch additional paths for live reload, separated by ",". i.e. "internal,api"`
	cRunIgnorePatternBrief = `custom ignore patterns for watch, separated by ",". i.e. ".git,node_modules". default patterns: node_modules, vendor, .*, _*, tmp, temp. Glob syntax: "*" matches any chars, "?" matches single char, "[abc]" matches char class. Note: patterns match directory names only, not paths`
	cRunControlBrief       = `enable loopback control endpoint for structured runtime status, logs and stop requests`
)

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
		`cRunControlBrief`:       cRunControlBrief,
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
		Control        bool     `name:"control"        brief:"{cRunControlBrief}"`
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

	root := runstate.CanonicalRoot(".")
	manager := runstate.NewManager(root)
	lock, lockErr := runstate.AcquireLock(root, manager.Status().SessionID)
	if lockErr != nil {
		mlog.Fatalf(`%v`, lockErr)
	}
	runCtx, cancel := context.WithCancel(ctx)
	app := &cRunApp{
		File:           in.File,
		Path:           filepath.FromSlash(in.Path),
		Options:        in.Extra,
		Args:           in.Args,
		WatchPaths:     in.WatchPaths,
		IgnorePatterns: in.IgnorePatterns,
		WorkspaceRoot:  root,
		State:          manager,
		Control:        in.Control,
		lock:           lock,
		cancel:         cancel,
		stopCh:         make(chan struct{}),
	}
	if in.Control {
		controlServer, controlErr := runstate.StartControl(runstate.ControlOptions{
			Root:    root,
			Manager: manager,
			Stop: func(stopCtx context.Context) error {
				app.Stop(stopCtx)
				return nil
			},
		})
		if controlErr != nil {
			if releaseErr := lock.Release(); releaseErr != nil {
				mlog.Printf("release run lock error: %v", releaseErr)
			}
			cancel()
			mlog.Fatalf(`start run control server error: %v`, controlErr)
		}
		app.controlServer = controlServer
	}
	dirty := gtype.NewBool()

	outputPath := app.genOutputPath()
	app.outputPath = outputPath
	ignorePatterns := app.effectiveIgnorePatterns()
	callbackFunc := func(event *gfsnotify.Event) {
		if !event.IsWrite() && !event.IsCreate() && !event.IsRemove() && !event.IsRename() {
			return
		}

		// Check if the file extension is 'go'.
		if gfile.ExtName(event.Path) != "go" {
			return
		}
		if shouldIgnoreWatchEvent(event.Path, root, outputPath, ignorePatterns) {
			return
		}

		// Variable `dirty` is used for running the changes only one in one second.
		if !dirty.Cas(false, true) {
			return
		}

		// With some delay in case of multiple code changes in very short interval.
		gtimer.SetTimeout(runCtx, 1500*gtime.MS, func(ctx context.Context) {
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
			if app.controlServer != nil {
				if closeErr := app.controlServer.Close(ctx); closeErr != nil {
					mlog.Printf("close control server error: %v", closeErr)
				}
			}
			if releaseErr := lock.Release(); releaseErr != nil {
				mlog.Printf("release run lock error: %v", releaseErr)
			}
			cancel()
			mlog.Fatal(err)
		}
	}

	go app.Run(runCtx, outputPath)

	gproc.AddSigHandlerShutdown(func(_ os.Signal) {
		app.Stop(ctx)
		os.Exit(0)
	})
	go gproc.Listen()
	<-app.stopCh
	return &cRunOutput{}, nil
}

// Run rebuilds and starts the application.
func (app *cRunApp) Run(ctx context.Context, outputPath string) {
	app.Rebuild(ctx, outputPath)
}

// Rebuild builds the Go program and restarts the application process.
func (app *cRunApp) Rebuild(ctx context.Context, outputPath string) {
	app.buildMu.Lock()
	defer app.buildMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if outputPath != "" {
		app.outputPath = outputPath
	}
	state := app.stateManager()
	app.processMu.Lock()
	if app.stopping {
		app.processMu.Unlock()
		return
	}
	previousGeneration := app.generation
	previousStatus := state.Status()
	state.BeginBuild(time.Now())
	app.processMu.Unlock()
	mlog.Printf("build: %s", app.File)
	state.AppendLog(runstate.LogSourceRun, runstate.LogStreamInfo, fmt.Sprintf("build: %s", app.File))

	buildResult, buildErr := app.buildBinary(ctx, outputPath)
	if !buildResult.Success {
		if buildResult.ExitCode == 0 && buildErr != nil {
			buildResult.ExitCode = -1
		}
		if len(buildResult.Errors) == 0 {
			buildResult.Errors = runstate.ParseBuildErrors(buildResult.Output)
		}
		state.CompleteBuild(buildResult)
		appendBuildOutputLogs(state, buildResult.Output)
		app.restoreAfterBuildFailure(previousGeneration, previousStatus)
		errorText := "build failed"
		if buildErr != nil {
			errorText = buildErr.Error()
		}
		mlog.Printf("build error: \n%s%s", buildResult.Output, errorText)
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, "build failed")
		return
	}
	if app.isStopping() {
		return
	}
	state.CompleteBuild(buildResult)
	appendBuildOutputLogs(state, buildResult.Output)
	if stopErr := app.stopCurrentProcess(ctx, 5*time.Second); stopErr != nil {
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("stop previous application failed: %v", stopErr))
	}
	if app.isStopping() {
		return
	}
	args, splitErr := cmdline.Split(app.Args)
	if splitErr != nil {
		state.MarkProcessExited(-1, splitErr.Error())
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("parse application arguments failed: %v", splitErr))
		return
	}
	runCommand := strings.TrimSpace(outputPath + " " + app.Args)
	mlog.Print(runCommand)
	state.AppendLog(runstate.LogSourceRun, runstate.LogStreamInfo, "run: "+runCommand)
	port := runstate.DetectPortFromArgs(args)
	generation := app.prepareGeneration()
	if generation == 0 {
		return
	}
	callbacks := runstate.ProcessCallbacks{
		OnLine: func(stream, line string) {
			app.handleApplicationLine(generation, stream, line)
		},
		OnExit: func(exitCode int, exitErr error) {
			app.handleProcessExit(generation, exitCode, exitErr)
		},
	}
	proc, startErr := app.startApplication(ctx, outputPath, args, callbacks)
	if startErr != nil {
		state.MarkProcessExited(-1, startErr.Error())
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("start application failed: %v", startErr))
		mlog.Printf("build running error: %s", startErr.Error())
		return
	}
	if !app.attachProcess(proc, generation, port) {
		if killErr := proc.Kill(); killErr != nil {
			state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("kill stopped application failed: %v", killErr))
		}
		return
	}
	mlog.Printf("build running pid: %d", proc.PID())
	state.AppendLog(runstate.LogSourceRun, runstate.LogStreamInfo, fmt.Sprintf("build running pid: %d", proc.PID()))
	if app.isStopping() {
		if stopErr := app.stopCurrentProcess(context.Background(), 5*time.Second); stopErr != nil {
			state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("stop application failed: %v", stopErr))
		}
	}
}

// buildBinary runs go build and captures structured output and diagnostics.
func (app *cRunApp) buildBinary(ctx context.Context, outputPath string) (runstate.BuildResult, error) {
	if app.buildFunc != nil {
		return app.buildFunc(ctx, outputPath)
	}
	started := time.Now()
	extraArgs, splitErr := cmdline.Split(app.Options)
	if splitErr != nil {
		finished := time.Now()
		result := runstate.BuildResult{
			ExitCode:   -1,
			StartedAt:  started,
			FinishedAt: finished,
			Output:     splitErr.Error(),
		}
		result.DurationMs = finished.Sub(started).Milliseconds()
		return result, splitErr
	}
	args := []string{"build", "-o", outputPath}
	args = append(args, extraArgs...)
	args = append(args, app.File)
	command := exec.CommandContext(ctx, "go", args...)
	command.Dir = app.workspaceRoot()
	output, err := command.CombinedOutput()
	result := runstate.BuildResult{
		StartedAt:  started,
		FinishedAt: time.Now(),
		Output:     string(output),
	}
	result.DurationMs = result.FinishedAt.Sub(result.StartedAt).Milliseconds()
	if err != nil {
		result.ExitCode = -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		}
		result.Errors = runstate.ParseBuildErrors(result.Output)
		return result, err
	}
	result.Success = true
	result.ExitCode = 0
	return result, nil
}

// startApplication starts the built binary using the injectable starter in tests.
func (app *cRunApp) startApplication(ctx context.Context, binary string, args []string, callbacks runstate.ProcessCallbacks) (runProcess, error) {
	if app.startFunc != nil {
		return app.startFunc(ctx, binary, args, callbacks)
	}
	return runstate.StartProcess(ctx, binary, args, callbacks)
}

// appendBuildOutputLogs records build output lines in structured logs.
func appendBuildOutputLogs(state *runstate.Manager, output string) {
	trimmed := strings.TrimRight(output, "\r\n")
	if trimmed == "" {
		return
	}
	for _, line := range strings.Split(trimmed, "\n") {
		state.AppendLog(runstate.LogSourceBuild, runstate.LogStreamOutput, strings.TrimRight(line, "\r"))
	}
}

// handleApplicationLine records application output, detects the listen port and mirrors output.
func (app *cRunApp) handleApplicationLine(generation uint64, stream, line string) {
	state := app.stateManager()
	state.AppendLog(runstate.LogSourceApp, runstate.LogStream(stream), line)
	if port := runstate.DetectPortFromLine(line); port > 0 {
		// While building, only an early callback from the new, unattached process
		// may publish its port. The old process can still be writing to its pipes.
		app.processMu.Lock()
		if !app.stopping && app.generation == generation && app.exitedGeneration != generation &&
			(app.process == nil || state.Status().Phase == runstate.PhaseRunning) {
			state.SetPort(port)
		}
		app.processMu.Unlock()
	}
	writer := os.Stdout
	if stream == "stderr" {
		writer = os.Stderr
	}
	if _, err := fmt.Fprintln(writer, line); err != nil {
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("write application output failed: %v", err))
	}
}

// handleProcessExit updates status when the active application exits unexpectedly.
func (app *cRunApp) handleProcessExit(generation uint64, exitCode int, exitErr error) {
	app.processMu.Lock()
	defer app.processMu.Unlock()
	if app.stopping || app.generation != generation {
		return
	}
	app.exitedGeneration = generation
	app.process = nil
	message := applicationExitMessage(exitCode, exitErr)
	state := app.stateManager()
	state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, message)
	state.MarkProcessExited(exitCode, message)
}

// applicationExitMessage formats an application exit description.
func applicationExitMessage(exitCode int, exitErr error) string {
	if exitErr != nil {
		return fmt.Sprintf("application exited: %v", exitErr)
	}
	return fmt.Sprintf("application exited with code %d", exitCode)
}

// stateManager returns the run state manager, creating one when absent in tests.
func (app *cRunApp) stateManager() *runstate.Manager {
	if app.State == nil {
		app.State = runstate.NewManager(app.workspaceRoot())
	}
	return app.State
}

// workspaceRoot returns the canonical workspace root.
func (app *cRunApp) workspaceRoot() string {
	if app.WorkspaceRoot != "" {
		return runstate.CanonicalRoot(app.WorkspaceRoot)
	}
	return runstate.CanonicalRoot(".")
}

// isStopping reports whether shutdown has started.
func (app *cRunApp) isStopping() bool {
	app.processMu.Lock()
	defer app.processMu.Unlock()
	return app.stopping
}

// prepareGeneration reserves a process generation identifier.
func (app *cRunApp) prepareGeneration() uint64 {
	app.processMu.Lock()
	defer app.processMu.Unlock()
	if app.stopping {
		return 0
	}
	app.generation++
	return app.generation
}

// attachProcess associates a started process with the active generation and marks it running.
// A generation whose exit was already observed is never attached or marked running.
func (app *cRunApp) attachProcess(proc runProcess, generation uint64, port int) bool {
	select {
	case <-proc.Done():
		return false
	default:
	}
	app.processMu.Lock()
	defer app.processMu.Unlock()
	if app.stopping || app.generation != generation || app.exitedGeneration == generation {
		return false
	}
	app.process = proc
	app.stateManager().MarkProcessStarted(proc.PID(), port)
	return true
}

// restoreAfterBuildFailure serializes the liveness check and restore with handleProcessExit.
func (app *cRunApp) restoreAfterBuildFailure(generation uint64, previous runstate.Status) {
	app.processMu.Lock()
	defer app.processMu.Unlock()
	if app.stopping || app.generation != generation || app.process == nil || previous.PID <= 0 {
		return
	}
	select {
	case <-app.process.Done():
		return
	default:
		app.stateManager().RestoreProcessAfterBuildFailure(previous.PID, previous.Port)
	}
}

// stopCurrentProcess terminates the currently attached application process.
func (app *cRunApp) stopCurrentProcess(ctx context.Context, grace time.Duration) error {
	app.processMu.Lock()
	proc := app.process
	app.process = nil
	app.generation++
	app.processMu.Unlock()
	if proc == nil {
		return nil
	}
	return proc.Terminate(ctx, grace)
}

// Stop shuts down the application, control server, discovery file, lock and binary.
func (app *cRunApp) Stop(ctx context.Context) {
	app.stopOnce.Do(func() {
		app.stop(ctx)
	})
}

// stop performs the shutdown sequence exactly once.
func (app *cRunApp) stop(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	app.processMu.Lock()
	app.stopping = true
	cancel := app.cancel
	app.processMu.Unlock()
	state := app.stateManager()
	// Gracefully terminate the running application before canceling the run context,
	// because context cancellation kills the child process immediately with SIGKILL.
	if stopErr := app.stopCurrentProcess(ctx, 5*time.Second); stopErr != nil {
		mlog.Printf("stop application error: %v", stopErr)
		state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("stop application failed: %v", stopErr))
	}
	if cancel != nil {
		cancel()
	}
	// Wait for any in-flight rebuild to finish before stopping shared runtime state.
	app.buildMu.Lock()
	state.MarkStopped()
	state.AppendLog(runstate.LogSourceRun, runstate.LogStreamInfo, "stopped")
	app.buildMu.Unlock()
	if app.controlServer != nil {
		if closeErr := app.controlServer.Close(ctx); closeErr != nil {
			mlog.Printf("close control server error: %v", closeErr)
			state.AppendLog(runstate.LogSourceRun, runstate.LogStreamError, fmt.Sprintf("close control server failed: %v", closeErr))
		}
	}
	if app.outputPath != "" {
		if removeErr := gfile.RemoveFile(app.outputPath); removeErr != nil {
			mlog.Printf("delete binary file error: %s", removeErr.Error())
		} else {
			mlog.Printf("deleted binary file: %s", app.outputPath)
		}
	}
	if app.lock != nil {
		if releaseErr := app.lock.Release(); releaseErr != nil {
			mlog.Printf("release run lock error: %v", releaseErr)
		}
	}
	app.processMu.Lock()
	if app.stopCh != nil {
		close(app.stopCh)
	}
	app.processMu.Unlock()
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
	".*",   // All hidden directories (covers .git, .svn, .hg, .idea, .vscode, .codebuddy, .claude, .cursor)
	"_*",   // Directories starting with underscore
	"tmp",  // Temporary working directories
	"temp", // Temporary working directories
}

// defaultIgnoredWatchFiles contains temporary file name patterns ignored by the watcher.
var defaultIgnoredWatchFiles = []string{
	"*.tmp",
	"*.temp",
	"*~",
	"*.swp",
	"*.swo",
}

// effectiveIgnorePatterns returns custom ignore patterns or the defaults.
func (app *cRunApp) effectiveIgnorePatterns() []string {
	if len(app.IgnorePatterns) > 0 {
		return app.IgnorePatterns
	}
	return defaultIgnorePatterns
}

// shouldIgnoreWatchEvent reports whether a file event should be ignored to avoid
// hot-reload loops from output binaries, temporary files, generated directories
// and hidden agent working directories.
func shouldIgnoreWatchEvent(eventPath, root, outputPath string, ignorePatterns []string) bool {
	if outputPath != "" {
		eventAbs, eventErr := filepath.Abs(eventPath)
		outputAbs, outputErr := filepath.Abs(outputPath)
		if eventErr == nil && outputErr == nil && eventAbs == outputAbs {
			return true
		}
	}
	baseName := filepath.Base(eventPath)
	for _, pattern := range defaultIgnoredWatchFiles {
		if matched, err := filepath.Match(pattern, baseName); err == nil && matched {
			return true
		}
	}
	relative, err := filepath.Rel(root, eventPath)
	if err != nil || relative == "." || strings.HasPrefix(relative, "..") {
		return false
	}
	parts := strings.Split(filepath.ToSlash(relative), "/")
	for index := 0; index < len(parts)-1; index++ {
		if isIgnoredDirName(parts[index], ignorePatterns) {
			return true
		}
	}
	return false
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
