// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Imports missing database configuration and initializes loggers for shared ORM instances.

package gins

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"weak"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/consts"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gutil"
)

// databaseInitializationMutex serializes cold configuration imports and DB initialization.
var databaseInitializationMutex sync.Mutex

// databaseLoggerState tracks initialized cores without retaining a removed
// group or its database. Each replacement has its own weak identity.
var databaseLoggerState sync.Map

// Database returns an instance of database ORM object with specified configuration group name.
// It panics if instance creation fails.
func Database(name ...string) gdb.DB {
	group := gdb.GetDefaultGroup()
	if len(name) > 0 && name[0] != "" {
		group = name[0]
	}
	// Probe the cache without running the driver before configuration is ready.
	if db := initializedDatabase(group); db != nil {
		return db
	}
	databaseInitializationMutex.Lock()
	defer databaseInitializationMutex.Unlock()
	if db := initializedDatabase(group); db != nil {
		return db
	}
	var (
		ctx           = context.Background()
		configMap     map[string]any
		configNodeKey = consts.ConfigNodeNameDatabase
	)
	// File configuration is optional when the group is configured in code.
	if configData, err := Config().Data(ctx); err == nil && len(configData) > 0 {
		if v, _ := gutil.MapPossibleItemByKey(configData, consts.ConfigNodeNameDatabase); v != "" {
			configNodeKey = v
		}
	}
	if v, err := Config().Get(ctx, configNodeKey); err == nil && !v.IsEmpty() {
		configMap = v.Map()
	}
	if len(configMap) == 0 && !gdb.IsConfigured() {
		if fileConfig, ok := Config().GetAdapter().(*gcfg.AdapterFile); ok {
			if _, err := fileConfig.GetFilePath(); err != nil {
				panic(gerror.WrapCode(gcode.CodeMissingConfiguration, err,
					`configuration not found, did you miss the configuration file or misspell the configuration file name`,
				))
			}
		}
		if !gdb.IsConfigured() {
			panic(gerror.NewCodef(
				gcode.CodeMissingConfiguration,
				`database initialization failed: configuration missing for database node "%s"`,
				consts.ConfigNodeNameDatabase,
			))
		}
	}
	if group == "" {
		group = gdb.GetDefaultGroup()
	}
	if len(configMap) > 0 && !hasDatabaseConfig(group) {
		loadDatabaseConfig(ctx, configMap)
	}
	db, err := gdb.Instance(group)
	if err != nil {
		panic(err)
	}
	initializeDatabaseLogger(ctx, db, configNodeKey)
	return db
}

// initializedDatabase returns only instances whose logger is ready, even after cache invalidation.
func initializedDatabase(group string) gdb.DB {
	db, ok := gdb.LookupInstance(group)
	if !ok {
		return nil
	}
	if _, ready := databaseLoggerState.Load(weak.Make(db.GetCore())); ready {
		return db
	}
	return nil
}

// initializeDatabaseLogger applies framework logger configuration once per DB instance.
func initializeDatabaseLogger(ctx context.Context, db gdb.DB, configNodeKey string) {
	core := db.GetCore()
	key := weak.Make(core)
	if _, ready := databaseLoggerState.Load(key); ready {
		return
	}
	var loggerConfigMap map[string]any
	loggerNodeName := fmt.Sprintf("%s.%s", configNodeKey, consts.ConfigNodeNameLogger)
	if v, err := Config().Get(ctx, loggerNodeName); err == nil && !v.IsEmpty() {
		loggerConfigMap = v.Map()
	}
	if len(loggerConfigMap) == 0 {
		if v, err := Config().Get(ctx, configNodeKey); err == nil && !v.IsEmpty() {
			loggerConfigMap = v.Map()
		}
	}
	if len(loggerConfigMap) > 0 {
		if logger, ok := db.GetLogger().(*glog.Logger); ok {
			if err := logger.SetConfigWithMap(loggerConfigMap); err != nil {
				panic(err)
			}
		}
	}
	databaseLoggerState.Store(key, struct{}{})
	runtime.AddCleanup(core, func(key weak.Pointer[gdb.Core]) {
		databaseLoggerState.Delete(key)
	}, key)
}

// loadDatabaseConfig registers missing groups from a grouped or single-node configuration.
func loadDatabaseConfig(ctx context.Context, configMap map[string]any) {
	for g, groupConfig := range configMap {
		cg := gdb.ConfigGroup{}
		switch value := groupConfig.(type) {
		case []any:
			for _, v := range value {
				if node := parseDBConfigNode(v); node != nil {
					cg = append(cg, *node)
				}
			}
		case map[string]any:
			if node := parseDBConfigNode(value); node != nil {
				cg = append(cg, *node)
			}
		}
		if len(cg) > 0 {
			setDatabaseConfigIfMissing(ctx, g, cg)
		}
	}
	// A single node always configures the literal default group.
	if node := parseDBConfigNode(configMap); node != nil && (node.Link != "" || node.Host != "") {
		setDatabaseConfigIfMissing(ctx, gdb.DefaultGroupName, gdb.ConfigGroup{*node})
	}
}

// hasDatabaseConfig distinguishes a missing group from a configured group with no nodes.
func hasDatabaseConfig(group string) bool {
	_, err := gdb.GetConfigGroup(group)
	return err == nil
}

// setDatabaseConfigIfMissing preserves programmatic settings for the target group.
func setDatabaseConfigIfMissing(ctx context.Context, group string, nodes gdb.ConfigGroup) {
	if hasDatabaseConfig(group) {
		intlog.Printf(ctx, "ignore configuration as it already exists for group: %s", group)
		return
	}
	intlog.Printf(ctx, "add configuration for group: %s", group)
	if err := gdb.SetConfigGroup(group, nodes); err != nil {
		panic(err)
	}
}

// parseDBConfigNode converts a configuration map to a database node.
func parseDBConfigNode(value any) *gdb.ConfigNode {
	nodeMap, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	var (
		node = &gdb.ConfigNode{}
		err  = gconv.Struct(nodeMap, node)
	)
	if err != nil {
		panic(err)
	}
	// Find possible `Link` configuration content.
	if _, v := gutil.MapPossibleItemByKey(nodeMap, "Link"); v != nil {
		node.Link = gconv.String(v)
	}
	return node
}
