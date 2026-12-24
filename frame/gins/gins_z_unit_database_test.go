// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Tests database instance creation and caching by configuration group.

package gins_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/frame/gins"
	"github.com/gogf/gf/v2/internal/instance"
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
		instance.Clear()
		gins.Config().SetAdapter(originalAdapter)
		gdb.SetDefaultGroup(originalGroup)
		if err := gdb.SetConfig(originalConfig); err != nil {
			t.Errorf("restore database config: %v", err)
		}
	})
	instance.Clear()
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
		t.Assert(g.DB(gdb.DefaultGroupName).GetGroup(), gdb.DefaultGroupName)
		t.Assert(g.DB(reportGroup) == db, true)
		t.Assert(g.DB("") == db, true)

		// An explicitly cached group must not mask the current default group.
		instance.Clear()
		explicit := g.DB(gdb.DefaultGroupName)
		t.Assert(g.DB().GetGroup(), reportGroup)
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

// Test_Database_UnifiedInstance checks that the facade and gdb share the same cached instance.
func Test_Database_UnifiedInstance(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adapter, err := gcfg.NewAdapterContent(`{"database":{"logger":{"prefix":"db-test"}}}`)
		t.AssertNil(err)
		setupDatabase(t, gdb.Config{
			gdb.DefaultGroupName: {{Type: testDBDriver}},
			reportGroup:          {{Type: testDBDriver, Host: "program"}},
		}, adapter)
		gdb.SetDefaultGroup(reportGroup)

		var (
			workers = 64
			dbs     = make(chan gdb.DB, workers)
			group   sync.WaitGroup
		)
		for i := 0; i < workers; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				dbs <- g.DB(reportGroup)
			}()
		}
		group.Wait()
		close(dbs)
		db := <-dbs
		for concurrentDB := range dbs {
			t.Assert(concurrentDB == db, true)
		}
		instanceDB, err := gdb.Instance(reportGroup)
		t.AssertNil(err)
		t.Assert(db == instanceDB, true)
		t.Assert(db.GetConfig().Host, "program")
		logger, ok := db.GetLogger().(*glog.Logger)
		t.Assert(ok, true)
		t.Assert(logger.GetConfig().Prefix, "db-test")
	})
}
