// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatih/color"

	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"
	"github.com/gogf/gf/v2/util/gutil"

	"github.com/gogf/gf/cmd/gf/v2/internal/cmd/genservice"
)

const (
	// genServiceDeprecationText is the notice users see in help and at runtime.
	genServiceDeprecationText = "DEPRECATED: gf gen service is deprecated"
	// genServiceRecommendationText is the recommended replacement shown to users.
	genServiceRecommendationText = "internal/service/user"
)

// Test_Gen_Service_DeprecationHelp checks `gf gen -h` and `gf gen service -h`.
func Test_Gen_Service_DeprecationHelp(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		defer gcmd.Init(os.Args...)

		command, err := gcmd.NewFromObject(Gen)
		t.AssertNil(err)

		var runErr error
		genHelp, err := captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "-h"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(strings.Contains(genHelp, "service"), true)
		t.Assert(strings.Contains(genHelp, "deprecated: parse struct"), true)

		serviceHelp, err := captureStdout(func() {
			_, runErr = command.RunWithSpecificArgs(ctx, []string{"gf", "service", "-h"})
		})
		t.AssertNil(err)
		t.AssertNil(runErr)
		t.Assert(strings.Contains(serviceHelp, "DESCRIPTION"), true)
		t.Assert(strings.Contains(serviceHelp, genServiceDeprecationText), true)
		t.Assert(strings.Contains(serviceHelp, genServiceRecommendationText), true)
		t.Assert(strings.Contains(serviceHelp, "module packages directly under the service directory"), true)
	})
}

// Test_Gen_Service_DeprecationNotice checks the notice printed when the command runs.
func Test_Gen_Service_DeprecationNotice(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		var (
			path      = gfile.Temp(guid.S())
			dstFolder = path + filepath.FromSlash("/service")
			srvFolder = gtest.DataPath("genservice", "logic")
			in        = genservice.CGenServiceInput{
				SrcFolder:       srvFolder,
				DstFolder:       dstFolder,
				DstFileNameCase: "Snake",
			}
		)
		err := gutil.FillStructWithDefault(&in)
		t.AssertNil(err)
		err = gfile.Mkdir(path)
		t.AssertNil(err)
		defer gfile.Remove(path)
		defer gfile.Remove(srvFolder + filepath.FromSlash("/logic.go"))

		var (
			output     string
			serviceErr error
		)
		output, err = captureColorOutput(func() {
			_, serviceErr = genservice.CGenService{}.Service(ctx, in)
		})
		t.AssertNil(err)
		t.AssertNil(serviceErr)
		t.Assert(strings.Count(output, genServiceDeprecationText), 1)
		t.Assert(strings.Contains(output, genServiceRecommendationText), true)
		t.Assert(strings.Contains(output, "done!"), true)
	})
}

// captureStdout reads text written to os.Stdout while fn runs.
func captureStdout(fn func()) (string, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	original := os.Stdout
	os.Stdout = writer
	defer func() {
		os.Stdout = original
	}()

	fn()
	if err = writer.Close(); err != nil {
		return "", err
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// captureColorOutput reads text written by the CLI logger while fn runs.
func captureColorOutput(fn func()) (string, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	original := color.Output
	color.Output = writer
	defer func() {
		color.Output = original
	}()

	fn()
	if err = writer.Close(); err != nil {
		return "", err
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return string(content), nil
}
