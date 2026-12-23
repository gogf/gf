// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Initializes and caches ORM instances by database configuration group.

package gins

import (
	"context"
	"fmt"
	"sync"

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

// databaseLoggerState tracks logger initialization without caching DB instances.
var databaseLoggerState struct {
	sync.Mutex
	dbs sync.Map
}

// Database returns an instance of database ORM object with specified configuration group name.
// Note that it panics if any error occurs duration instance creating.
func Database(name ...string) gdb.DB {
	ctx := context.Background()
	group := gdb.GetDefaultGroup()
	if len(name) > 0 && name[0] != "" {
		group = name[0]
	}
	if db, err := gdb.Instance(group); err == nil && isDatabaseInitialized(group, db) {
		return db
	}
	databaseInitializationMutex.Lock()
	defer databaseInitializationMutex.Unlock()
	if db, err := gdb.Instance(group); err == nil && isDatabaseInitialized(group, db) {
		return db
	}
	var (
		configMap     map[string]any
		configNodeKey = consts.ConfigNodeNameDatabase
	)
	// It ignores returned error to avoid file no found error while it's not necessary.
	if configData, _ := Config().Data(ctx); len(configData) > 0 {
		if v, _ := gutil.MapPossibleItemByKey(configData, consts.ConfigNodeNameDatabase); v != "" {
			configNodeKey = v
		}
	}
	if v, _ := Config().Get(ctx, configNodeKey); !v.IsEmpty() {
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
		if len(configMap) == 0 && !gdb.IsConfigured() {
			panic(gerror.NewCodef(
				gcode.CodeMissingConfiguration,
				`database initialization failed: configuration missing for database node "%s"`,
				consts.ConfigNodeNameDatabase,
			))
		}
	}
	if len(name) > 0 && name[0] != "" {
		group = name[0]
	} else if group == "" {
		group = gdb.GetDefaultGroup()
	}
	if len(configMap) > 0 && !hasDatabaseConfig(group) {
		loadDatabaseConfig(ctx, configMap)
	}
	db, err := gdb.Instance(group)
	if err != nil {
		panic(err)
	}
	initializeDatabaseLogger(ctx, db, group, configNodeKey)
	return db
}

// isDatabaseInitialized reports whether framework initialization completed for the DB instance.
func isDatabaseInitialized(group string, db gdb.DB) bool {
	cached, ok := databaseLoggerState.dbs.Load(group)
	return ok && cached == db
}

// initializeDatabaseLogger applies framework logger configuration once per DB instance.
func initializeDatabaseLogger(ctx context.Context, db gdb.DB, group, configNodeKey string) {
	var loggerConfigMap map[string]any
	loggerNodeName := fmt.Sprintf("%s.%s", configNodeKey, consts.ConfigNodeNameLogger)
	if v, _ := Config().Get(ctx, loggerNodeName); !v.IsEmpty() {
		loggerConfigMap = v.Map()
	}
	if len(loggerConfigMap) == 0 {
		if v, _ := Config().Get(ctx, configNodeKey); !v.IsEmpty() {
			loggerConfigMap = v.Map()
		}
	}
	databaseLoggerState.Lock()
	defer databaseLoggerState.Unlock()
	if cached, ok := databaseLoggerState.dbs.Load(group); ok && cached == db {
		return
	}
	if len(loggerConfigMap) > 0 {
		if logger, ok := db.GetLogger().(*glog.Logger); ok {
			if err := logger.SetConfigWithMap(loggerConfigMap); err != nil {
				panic(err)
			}
		}
	}
	databaseLoggerState.dbs.Store(group, db)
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
	if err != nil && gerror.Code(err) != gcode.CodeInvalidParameter {
		panic(err)
	}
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
