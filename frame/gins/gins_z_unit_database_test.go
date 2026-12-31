// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Tests database instance creation and caching by configuration group.

package gins_test

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/frame/gins"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Database(t *testing.T) {
	databaseContent := gfile.GetContents(
		gtest.DataPath("database", "config.toml"),
	)
	gtest.C(t, func(t *gtest.T) {
		var err error
		dirPath := gfile.Temp(gtime.TimestampNanoStr())
		err = gfile.Mkdir(dirPath)
		t.AssertNil(err)
		defer gfile.Remove(dirPath)

		name := "config.toml"
		err = gfile.PutContents(gfile.Join(dirPath, name), databaseContent)
		t.AssertNil(err)

		err = gins.Config().GetAdapter().(*gcfg.AdapterFile).AddPath(dirPath)
		t.AssertNil(err)

		defer gins.Config().GetAdapter().(*gcfg.AdapterFile).Clear()

		// for gfsnotify callbacks to refresh cache of config file
		time.Sleep(500 * time.Millisecond)

		// fmt.Println("gins Test_Database", Config().Get("test"))
		var (
			db        = gins.Database()
			dbDefault = gins.Database("default")
		)
		t.AssertNE(db, nil)
		t.AssertNE(dbDefault, nil)

		t.Assert(db.PingMaster(), nil)
		t.Assert(db.PingSlave(), nil)
		t.Assert(dbDefault.PingMaster(), nil)
		t.Assert(dbDefault.PingSlave(), nil)
	})
}

const (
	testDBDriver = "default" // Built-in driver, no connection required.
	reportGroup  = "report"
)

// setupDatabase isolates cold lookups and restores the original configuration after each test.
func setupDatabase(t *gtest.T, config gdb.Config, adapter gcfg.Adapter) {
	t.Helper()
	var (
		originalConfig  = gdb.GetAllConfig()
		originalGroup   = gdb.GetDefaultGroup()
		originalAdapter = gins.Config().GetAdapter()
	)
	t.Cleanup(func() {
		gins.Config().SetAdapter(originalAdapter)
		gdb.SetDefaultGroup(originalGroup)
		if err := gdb.SetConfig(originalConfig); err != nil {
			t.Errorf("restore database config: %v", err)
		}
	})
	gins.Config().SetAdapter(adapter)
	t.AssertNil(gdb.SetConfig(config))
}

// Test_Database_DefaultGroupCache checks that lookups share an instance only for the same resolved group.
func Test_Database_DefaultGroupCache(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adapter, err := gcfg.NewAdapterContent()
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{
			gdb.DefaultGroupName: {{Type: testDBDriver}},
			reportGroup:          {{Type: testDBDriver}},
		}, adapter)
		gdb.SetDefaultGroup(reportGroup)

		// An implicit lookup must not populate the literal "default" cache entry.
		db := g.DB()
		t.Assert(db.GetGroup(), reportGroup)
		explicit := g.DB(gdb.DefaultGroupName)
		t.Assert(explicit.GetGroup(), gdb.DefaultGroupName)
		t.Assert(g.DB(reportGroup) == db, true)
		t.Assert(g.DB("") == db, true)

		// Both entry points must observe the same cache invalidation.
		gdb.SetDefaultGroup(gdb.DefaultGroupName)
		current, err := gdb.Instance(gdb.DefaultGroupName)
		t.AssertNil(err)
		t.Assert(g.DB() == current, true)
		t.Assert(g.DB() != explicit, true)
	})
}

// switchingAdapter changes the default between cache key selection and ORM creation.
type switchingAdapter struct {
	gcfg.Adapter
	once sync.Once
}

// Data forces the interleaving once without relying on goroutine scheduling.
func (a *switchingAdapter) Data(ctx context.Context) (map[string]any, error) {
	a.once.Do(func() { gdb.SetDefaultGroup(reportGroup) })
	return a.Adapter.Data(ctx)
}

// Test_Database_DefaultGroupSwitch checks the cache key when the default changes during initialization.
func Test_Database_DefaultGroupSwitch(t *testing.T) {
	for _, tc := range []struct {
		name, initial, want string
		fromFile            bool
	}{
		{"empty", "", reportGroup, false},
		{"named", gdb.DefaultGroupName, gdb.DefaultGroupName, false},
		{"file", "", reportGroup, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				adapter, err := gcfg.NewAdapterContent(`{"database":{"report":{"type":"default","host":"file"}}}`)
				t.AssertNil(err)
				config := gdb.Config{tc.initial: {{Type: testDBDriver}}}
				if !tc.fromFile {
					config[reportGroup] = gdb.ConfigGroup{{Type: testDBDriver}}
				}
				setupDatabase(t, config, &switchingAdapter{Adapter: adapter})
				gdb.SetDefaultGroup(tc.initial)
				first := g.DB()
				t.Assert(gdb.GetDefaultGroup(), reportGroup)
				t.Assert(first.GetGroup(), tc.want)
				t.Assert(g.DB(tc.want) == first, true)

				gdb.SetDefaultGroup(tc.initial)
				original := g.DB()
				t.Assert(original.GetGroup(), tc.initial)
				t.Assert(g.DB("") == original, true)
			})
		})
	}
}

// Test_Database_ConfigPrecedence protects programmatic overrides for both file formats.
func Test_Database_ConfigPrecedence(t *testing.T) {
	// Missing requests exercise both overwrite paths regardless of map iteration order.
	for _, tc := range []struct {
		name    string
		content string
		wantErr gcode.Code
	}{
		{"mixed", `{"database":{"default":{"type":"default","host":"file"},"report":{"type":"default","host":"reports"}}}`, nil},
		{"list", `{"database":{"report":[null,{"type":"default","host":"reports"}]}}`, nil},
		{"grouped", `{"database":{"default":{"type":"default","host":"file"}}}`, gcode.CodeInvalidConfiguration},
		{"single", `{"database":{"type":"default","host":"file"}}`, gcode.CodeInvalidConfiguration},
		{"invalid", `{"database":{"report":{"link":"invalid"}}}`, gcode.CodeInvalidParameter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				adapter, err := gcfg.NewAdapterContent(tc.content)
				t.AssertNil(err)
				setupDatabase(t, gdb.Config{
					gdb.DefaultGroupName: {{Type: testDBDriver, Host: "program"}},
				}, adapter)
				gdb.SetDefaultGroup(reportGroup)
				if tc.wantErr == nil {
					db := g.DB()
					t.Assert(db.GetGroup(), reportGroup)
					t.Assert(db.GetConfig().Host, "reports")
				} else {
					err = g.Try(t.Context(), func(context.Context) { g.DB() })
					t.Assert(gerror.Code(err), tc.wantErr)
				}
				// Even an invalid report link must not prevent opening the configured default.
				t.Assert(g.DB(gdb.DefaultGroupName).GetConfig().Host, "program")
			})
		})
	}
}

// failingDriver counts attempts to initialize a configured group.
type failingDriver struct {
	calls int
	err   error
}

// New fails even when the driver is selected from a valid configuration.
func (d *failingDriver) New(*gdb.Core, *gdb.ConfigNode) (gdb.DB, error) {
	d.calls++
	return nil, d.err
}

// Test_Database_DriverError ensures a configured driver is never retried as a missing group.
func Test_Database_DriverError(t *testing.T) {
	const driverName = "gins_failing_driver"
	for _, code := range []gcode.Code{gcode.CodeInternalError, gcode.CodeInvalidConfiguration} {
		t.Run(code.Message(), func(t *testing.T) {
			gtest.C(t, func(t *gtest.T) {
				driver := &failingDriver{err: gerror.NewCode(code, "driver initialization failed")}
				t.AssertNil(gdb.Register(driverName, driver))
				adapter, err := gcfg.NewAdapterContent(`{"database":{"report":{"type":"default"}}}`)
				t.AssertNil(err)
				setupDatabase(t, gdb.Config{reportGroup: {{Type: driverName}}}, adapter)

				err = g.Try(t.Context(), func(context.Context) { g.DB(reportGroup) })
				t.Assert(driver.calls, 1)
				t.Assert(err == driver.err, true)
			})
		})
	}
}

// Test_Database_MissingConfig checks both missing files and missing database sections.
func Test_Database_MissingConfig(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		file, err := gcfg.NewAdapterFile(gfile.Join(t.TempDir(), "missing.toml"))
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{}, file)
		lookup := func(context.Context) { g.DB() }
		err = g.Try(t.Context(), lookup)
		t.Assert(gerror.Code(err), gcode.CodeMissingConfiguration)
		t.Assert(gerror.HasCode(err, gcode.CodeNotFound), true)

		content, err := gcfg.NewAdapterContent(`{"other":true}`)
		t.AssertNil(err)
		gins.Config().SetAdapter(content)
		err = g.Try(t.Context(), lookup)
		t.Assert(gerror.Code(err), gcode.CodeMissingConfiguration)
		t.Assert(gerror.HasCode(err, gcode.CodeNotFound), false)
	})
}

// Test_Database_LoggerError verifies that a failed logger setup is not marked as complete.
func Test_Database_LoggerError(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adapter, err := gcfg.NewAdapterContent(`{"database":{"logger":{"level":"invalid"}}}`)
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{reportGroup: {{Type: testDBDriver}}}, adapter)
		err = g.Try(t.Context(), func(context.Context) { g.DB(reportGroup) })
		t.Assert(gerror.Code(err), gcode.CodeInvalidParameter)

		t.AssertNil(adapter.SetContent(`{"database":{"logger":{"prefix":"recovered"}}}`))
		logger := g.DB(reportGroup).GetLogger().(*glog.Logger)
		t.Assert(logger.GetConfig().Prefix, "recovered")
	})
}

// Test_Database_RemovedGroup verifies that logger readiness cannot keep an
// invalidated ORM instance alive and that a replacement gets its own config.
func Test_Database_RemovedGroup(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adapter, err := gcfg.NewAdapterContent(`{"database":{"logger":{"prefix":"before"}}}`)
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{reportGroup: {{Type: testDBDriver}}}, adapter)
		previous := weak.Make(g.DB(reportGroup).GetCore())
		t.AssertNil(gdb.SetConfig(gdb.Config{}))
		_, found := gdb.LookupInstance(reportGroup)
		t.Assert(found, false)
		runtime.GC()
		t.AssertNil(previous.Value())

		t.AssertNil(adapter.SetContent(`{"database":{"logger":{"prefix":"after"}}}`))
		t.AssertNil(gdb.SetConfigGroup(reportGroup, gdb.ConfigGroup{{Type: testDBDriver}}))
		logger := g.DB(reportGroup).GetLogger().(*glog.Logger)
		t.Assert(logger.GetConfig().Prefix, "after")
	})
}

// Test_Database_UnifiedInstance checks that concurrent callers see the same ready instance
// even if the empty default switches while the first caller reads configuration.
func Test_Database_UnifiedInstance(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		const workers = 64
		adapter, err := gcfg.NewAdapterContent(`{"database":{"logger":{"prefix":"db-test"}}}`)
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{
			reportGroup: {{Type: testDBDriver, Host: "program"}},
		}, &switchingAdapter{Adapter: adapter})
		gdb.SetDefaultGroup("")

		var (
			start = make(chan struct{})
			dbs   [workers]gdb.DB
			group sync.WaitGroup
		)
		for i := range dbs {
			group.Go(func() {
				<-start
				dbs[i] = g.DB()
				logger, ok := dbs[i].GetLogger().(*glog.Logger)
				if !ok || logger.GetConfig().Prefix != "db-test" {
					t.Errorf("worker %d received an uninitialized logger", i)
				}
			})
		}
		close(start)
		group.Wait()
		db, err := gdb.Instance(reportGroup)
		t.AssertNil(err)
		t.Assert(db.GetConfig().Host, "program")
		for _, got := range dbs {
			t.Assert(got == db, true)
		}
	})
}
