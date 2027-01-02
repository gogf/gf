// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Tests ORM configuration and default group handling.

package gdb

import (
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gtype"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/test/gtest"
)

func Test_Core_SetDebug_GetDebug(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Save original config and restore after test
		originalConfig := configs.config
		defer func() {
			configs.config = originalConfig
		}()

		// Create a test configuration
		configs.config = make(Config)
		testNode := ConfigNode{
			Host: "127.0.0.1",
			Port: "3306",
			User: "root",
			Pass: "123456",
			Name: "test_db",
			Type: "mysql",
		}
		err := AddConfigNode("test_group", testNode)
		t.AssertNil(err)

		// Create Core instance
		node, err := GetConfigGroup("test_group")
		t.AssertNil(err)
		core := &Core{
			group:  "test_group",
			config: &node[0],
			debug:  gtype.NewBool(false),
		}

		// Test default value
		result := core.GetDebug()
		t.Assert(result, false)

		// Test setting debug to true
		core.SetDebug(true)
		result = core.GetDebug()
		t.Assert(result, true)

		// Test setting debug to false
		core.SetDebug(false)
		result = core.GetDebug()
		t.Assert(result, false)
	})
}

func Test_Core_SetDryRun_GetDryRun(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Save original config and restore after test
		originalConfig := configs.config
		defer func() {
			configs.config = originalConfig
		}()

		// Create a test configuration
		configs.config = make(Config)
		testNode := ConfigNode{
			Host:   "127.0.0.1",
			Port:   "3306",
			User:   "root",
			Pass:   "123456",
			Name:   "test_db",
			Type:   "mysql",
			DryRun: false,
		}
		err := AddConfigNode("test_group", testNode)
		t.AssertNil(err)

		// Create Core instance
		node, err := GetConfigGroup("test_group")
		t.AssertNil(err)
		core := &Core{
			group:  "test_group",
			config: &node[0],
		}

		// Test default value
		result := core.GetDryRun()
		t.Assert(result, false)

		// Test setting dry run to true
		core.SetDryRun(true)
		result = core.GetDryRun()
		t.Assert(result, true)

		// Test setting dry run to false
		core.SetDryRun(false)
		result = core.GetDryRun()
		t.Assert(result, false)
	})
}

func Test_Core_SetLogger_GetLogger(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Create Core instance
		core := &Core{}

		// Test setting custom logger
		customLogger := glog.New()
		core.SetLogger(customLogger)
		result := core.GetLogger()
		t.Assert(result, customLogger)

		// Test setting nil logger
		core.SetLogger(nil)
		result = core.GetLogger()
		t.Assert(result, nil)
	})
}

func Test_Core_SetMaxConnections(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Create Core instance
		core := &Core{}

		// Test SetMaxIdleConnCount
		core.SetMaxIdleConnCount(10)
		t.Assert(core.dynamicConfig.MaxIdleConnCount, 10)

		// Test SetMaxOpenConnCount
		core.SetMaxOpenConnCount(20)
		t.Assert(core.dynamicConfig.MaxOpenConnCount, 20)

		// Test SetMaxConnLifeTime
		testDuration := time.Hour
		core.SetMaxConnLifeTime(testDuration)
		t.Assert(core.dynamicConfig.MaxConnLifeTime, testDuration)

		// Test SetMaxIdleConnTime
		idleTimeDuration := 30 * time.Minute
		core.SetMaxIdleConnTime(idleTimeDuration)
		t.Assert(core.dynamicConfig.MaxIdleConnTime, idleTimeDuration)
	})
}

func Test_Core_GetCache(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Create Core instance
		core := &Core{}

		cache := core.GetCache()
		// Cache might be nil if not initialized, so we just test that the call doesn't panic
		_ = cache
	})
}

func Test_Core_GetGroup(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Create Core instance
		core := &Core{
			group: "test_group",
		}

		group := core.GetGroup()
		t.Assert(group, "test_group")
	})
}

func Test_Core_GetPrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// Save original config and restore after test
		originalConfig := configs.config
		defer func() {
			configs.config = originalConfig
		}()

		// Create a test configuration
		configs.config = make(Config)
		testNode := ConfigNode{
			Host:   "127.0.0.1",
			Port:   "3306",
			User:   "root",
			Pass:   "123456",
			Name:   "test_db",
			Type:   "mysql",
			Prefix: "gf_",
		}
		err := AddConfigNode("test_group", testNode)
		t.AssertNil(err)

		// Create Core instance
		node, err := GetConfigGroup("test_group")
		t.AssertNil(err)
		core := &Core{
			group:  "test_group",
			config: &node[0],
		}

		prefix := core.GetPrefix()
		t.Assert(prefix, "gf_")
	})
}

// setupDefaultGroupTest isolates group lookups using the built-in driver without a database connection.
func setupDefaultGroupTest(t *gtest.T, groups ...string) {
	t.Helper()
	const driver = "default"
	var (
		originalConfig = GetAllConfig()
		originalGroup  = GetDefaultGroup()
		config         = make(Config, len(groups))
	)
	t.Cleanup(func() {
		SetDefaultGroup(originalGroup)
		if err := SetConfig(originalConfig); err != nil {
			t.Errorf("restore database config: %v", err)
		}
	})
	for _, group := range groups {
		config[group] = ConfigGroup{{Type: driver}}
	}
	t.AssertNil(SetConfig(config))
	SetDefaultGroup(DefaultGroupName)
}

// Test_LookupInstance verifies that cache probes never create instances or outlive invalidation.
func Test_LookupInstance(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setupDefaultGroupTest(t, DefaultGroupName, "")
		SetDefaultGroup("")
		db, ok := LookupInstance()
		t.Assert(ok, false)
		t.AssertNil(db)

		shared, err := Instance()
		t.AssertNil(err)
		t.Assert(shared.GetGroup(), "")
		db, ok = LookupInstance("")
		t.Assert(ok, true)
		t.Assert(db == shared, true)

		t.AssertNil(SetConfig(Config{}))
		_, ok = LookupInstance("")
		t.Assert(ok, false)
	})
}

// Test_SetDefaultGroup_Concurrent checks both default lookups during and after group changes.
func Test_SetDefaultGroup_Concurrent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		const (
			alternate  = "report"
			iterations = 32
		)
		setupDefaultGroupTest(t, DefaultGroupName, alternate)
		var (
			readers sync.WaitGroup
			start   = make(chan struct{})
		)
		// Readers may observe either group. Only NewByGroup returns an instance we own.
		read := func(open func(...string) (DB, error), independent bool) {
			<-start
			for range iterations {
				db, err := open()
				if err != nil {
					t.Errorf("default group lookup failed: %v", err)
					return
				}
				group := db.GetGroup()
				if independent {
					if err := db.Close(t.Context()); err != nil {
						t.Errorf("closing NewByGroup instance for %q failed: %v", group, err)
					}
				}
				if group != DefaultGroupName && group != alternate {
					t.Errorf("unexpected default group %q", group)
					return
				}
			}
		}
		readers.Go(func() { read(Instance, false) })
		readers.Go(func() { read(NewByGroup, true) })
		close(start)
		for range iterations {
			SetDefaultGroup(alternate)
			SetDefaultGroup(DefaultGroupName)
		}
		readers.Wait()

		// Omitted and explicitly empty names must both follow each switch exactly.
		for _, want := range []string{alternate, DefaultGroupName} {
			SetDefaultGroup(want)
			shared, err := Instance()
			t.AssertNil(err)
			t.Assert(shared.GetGroup(), want)
			explicit, err := Instance(want)
			t.AssertNil(err)
			t.Assert(explicit == shared, true)
			empty, err := Instance("")
			t.AssertNil(err)
			t.Assert(empty == shared, true)

			assertIndependent := func(db DB, err error) {
				t.AssertNil(err)
				group := db.GetGroup()
				t.AssertNil(db.Close(t.Context()))
				t.Assert(group, want)
			}
			assertIndependent(NewByGroup())
			assertIndependent(NewByGroup(""))
		}
	})
}

// Test_GetDefaultGroup_NotClearInstances checks that reading the default preserves the cached instance.
func Test_GetDefaultGroup_NotClearInstances(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		setupDefaultGroupTest(t, DefaultGroupName)

		db1, err := Instance()
		t.AssertNil(err)
		t.AssertNE(db1, nil)

		t.Assert(GetDefaultGroup(), DefaultGroupName)
		t.Assert(instances.Size(), 1)

		db2, err := Instance()
		t.AssertNil(err)
		t.Assert(db1 == db2, true)
	})
}
