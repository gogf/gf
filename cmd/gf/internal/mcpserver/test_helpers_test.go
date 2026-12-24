// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package mcpserver

import (
	"context"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/test/gtest"
)

// testEmptyOutput is a reusable empty command output.
type testEmptyOutput struct{}

// testVersionObject defines a synthetic version command.
type testVersionObject struct {
	g.Meta `name:"version" brief:"show version"`
}

// testVersionInput is the input for the synthetic version command.
type testVersionInput struct {
	g.Meta `name:"version"`
}

// Version is the handler of the synthetic version command.
func (testVersionObject) Version(_ context.Context, _ testVersionInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// testEnvObject defines a synthetic env command.
type testEnvObject struct {
	g.Meta `name:"env" brief:"show environment"`
}

// testEnvInput is the input for the synthetic env command.
type testEnvInput struct {
	g.Meta `name:"env"`
}

// Env is the handler of the synthetic env command.
func (testEnvObject) Env(_ context.Context, _ testEnvInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// testDaoObject defines a synthetic gen dao command.
type testDaoObject struct {
	g.Meta `name:"dao" brief:"generate dao" dc:"generate data access files"`
}

// testDaoInput defines typed arguments for the synthetic gen dao command.
type testDaoInput struct {
	g.Meta `name:"dao"`
	Path   string   `name:"path"    brief:"output path" d:"internal"`
	Count  int      `name:"count"   brief:"retry count" d:"2"`
	Ratio  float64  `name:"ratio"   brief:"ratio value" d:"1.5"`
	Active bool     `name:"active"  brief:"active flag" orphan:"true"`
	Items  []string `name:"items"   brief:"unsupported slice type"`
	Target string   `name:"target"  brief:"target name" arg:"true"`
}

// Dao is the handler of the synthetic gen dao command.
func (testDaoObject) Dao(_ context.Context, _ testDaoInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// testCtrlObject defines a synthetic gen ctrl command.
type testCtrlObject struct {
	g.Meta `name:"ctrl" brief:"generate controllers"`
}

// testCtrlInput defines typed arguments for the synthetic gen ctrl command.
type testCtrlInput struct {
	g.Meta        `name:"ctrl"`
	SrcFolder     string `name:"srcFolder"     brief:"api source folder" d:"api"`
	DstFolder     string `name:"dstFolder"     brief:"controller destination" d:"internal/controller"`
	SdkPath       string `name:"sdkPath"       brief:"sdk path"`
	SdkStdVersion bool   `name:"sdkStdVersion" brief:"std version" orphan:"true"`
	SdkNoV1       bool   `name:"sdkNoV1"       brief:"no v1" orphan:"true"`
	Clear         bool   `name:"clear"         brief:"clear generated files" orphan:"true"`
	Merge         bool   `name:"merge"         brief:"merge controller files" orphan:"true"`
}

// Ctrl is the handler of the synthetic gen ctrl command.
func (testCtrlObject) Ctrl(_ context.Context, _ testCtrlInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// testInitObject defines a synthetic init command.
type testInitObject struct {
	g.Meta `name:"init" brief:"initialize project"`
}

// testInitInput defines typed arguments for the synthetic init command.
type testInitInput struct {
	g.Meta  `name:"init"`
	Name    string `name:"NAME"    arg:"true" brief:"project name"`
	Mono    bool   `name:"mono"    brief:"mono repo" orphan:"true"`
	MonoApp bool   `name:"monoApp" brief:"mono repo app" orphan:"true"`
	Update  bool   `name:"update"  brief:"update dependencies" orphan:"true"`
	Module  string `name:"module"  brief:"module path"`
	Repo    string `name:"repo"    brief:"template repository"`
}

// Init is the handler of the synthetic init command.
func (testInitObject) Init(_ context.Context, _ testInitInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// testEnumsObject defines a synthetic gen enums command.
type testEnumsObject struct {
	g.Meta `name:"enums" brief:"generate enums"`
}

// testEnumsInput is the input for the synthetic gen enums command.
type testEnumsInput struct {
	g.Meta `name:"enums"`
	Src    string   `name:"src" brief:"source folder" d:"api"`
	Path   string   `name:"path" brief:"output path" d:"internal/packed/packed_enums.go"`
	Prefix []string `name:"prefixes" brief:"package prefixes"`
}

// Enums is the handler of the synthetic gen enums command.
func (testEnumsObject) Enums(_ context.Context, _ testEnumsInput) (*testEmptyOutput, error) {
	return &testEmptyOutput{}, nil
}

// newTestCommandTree builds a gf-like command tree with allowlisted and excluded commands.
func newTestCommandTree(t *gtest.T) *gcmd.Command {
	root := &gcmd.Command{Name: "gf"}
	version, err := gcmd.NewFromObject(&testVersionObject{})
	t.AssertNil(err)
	env, err := gcmd.NewFromObject(&testEnvObject{})
	t.AssertNil(err)
	dao, err := gcmd.NewFromObject(&testDaoObject{})
	t.AssertNil(err)
	enums, err := gcmd.NewFromObject(&testEnumsObject{})
	t.AssertNil(err)
	ctrl, err := gcmd.NewFromObject(&testCtrlObject{})
	t.AssertNil(err)
	initCommand, err := gcmd.NewFromObject(&testInitObject{})
	t.AssertNil(err)
	gen := &gcmd.Command{Name: "gen", Brief: "generate files"}
	t.AssertNil(gen.AddCommand(dao, enums, ctrl))
	t.AssertNil(root.AddCommand(initCommand))
	run := &gcmd.Command{Name: "run", Brief: "run project"}
	t.AssertNil(root.AddCommand(version, env, gen, run))
	return root
}

// fakeRunner records invocations and returns configurable results.
type fakeRunner struct {
	mu      sync.Mutex                                               // mu protects calls and runFunc.
	calls   []runnerInput                                            // calls stores recorded invocations.
	result  runnerResult                                             // result is returned when runFunc is nil.
	err     error                                                    // err is returned when runFunc is nil.
	runFunc func(context.Context, runnerInput) (runnerResult, error) // runFunc optionally overrides Run behavior.
}

// Run records the invocation and returns the configured outcome.
func (f *fakeRunner) Run(ctx context.Context, input runnerInput) (runnerResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, input)
	runFunc := f.runFunc
	result := f.result
	err := f.err
	f.mu.Unlock()
	if runFunc != nil {
		return runFunc(ctx, input)
	}
	return result, err
}

// Calls returns a copy of recorded invocations.
func (f *fakeRunner) Calls() []runnerInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runnerInput{}, f.calls...)
}
