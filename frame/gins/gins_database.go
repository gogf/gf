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

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/consts"
	"github.com/gogf/gf/v2/internal/instance"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/os/glog"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gutil"
)

// Database returns an instance of database ORM object with specified configuration group name.
// Note that it panics if any error occurs duration instance creating.
func Database(name ...string) gdb.DB {
	var (
		ctx        = context.Background()
		group      string
		retryGroup string
	)

	// Use the effective group for both implicit and explicit cache lookups.
	if len(name) > 0 && name[0] != "" {
		group = name[0]
	} else {
		group = gdb.GetDefaultGroup()
	}
	instanceKey := fmt.Sprintf("%s.%s", frameCoreComponentNameDatabase, group)
	db := instance.GetOrSetFuncLock(instanceKey, func() any {
		// It ignores returned error to avoid file no found error while it's not necessary.
		var (
			configMap     map[string]any
			configNodeKey = consts.ConfigNodeNameDatabase
		)
		// It firstly searches the configuration of the instance name.
		if configData, _ := Config().Data(ctx); len(configData) > 0 {
			if v, _ := gutil.MapPossibleItemByKey(configData, consts.ConfigNodeNameDatabase); v != "" {
				configNodeKey = v
			}
		}
		if v, _ := Config().Get(ctx, configNodeKey); !v.IsEmpty() {
			configMap = v.Map()
		}
		// No configuration found, it formats and panics error.
		if len(configMap) == 0 && !gdb.IsConfigured() {
			// File configuration object checks.
			var err error
			if fileConfig, ok := Config().GetAdapter().(*gcfg.AdapterFile); ok {
				if _, err = fileConfig.GetFilePath(); err != nil {
					panic(gerror.WrapCode(gcode.CodeMissingConfiguration, err,
						`configuration not found, did you miss the configuration file or misspell the configuration file name`,
					))
				}
			}
			// Panic if nothing found in Config object or in gdb configuration.
			if len(configMap) == 0 && !gdb.IsConfigured() {
				panic(gerror.NewCodef(
					gcode.CodeMissingConfiguration,
					`database initialization failed: configuration missing for database node "%s"`,
					consts.ConfigNodeNameDatabase,
				))
			}
		}

		// An already configured group must not depend on unrelated file entries.
		if len(configMap) > 0 && !hasDatabaseConfig(group) {
			loadDatabaseConfig(ctx, configMap)
		}

		// NewByGroup resolves an empty argument again. Never cache a different
		// group under the empty key if the default changed during initialization.
		if db, err := gdb.NewByGroup(group); err == nil {
			if group == "" {
				retryGroup = db.GetGroup()
			}
			if retryGroup != "" {
				if err := db.Close(ctx); err != nil {
					panic(err)
				}
				return nil
			}
			// Initialize logger for ORM.
			var (
				loggerConfigMap map[string]any
				loggerNodeName  = fmt.Sprintf("%s.%s", configNodeKey, consts.ConfigNodeNameLogger)
			)
			if v, _ := Config().Get(ctx, loggerNodeName); !v.IsEmpty() {
				loggerConfigMap = v.Map()
			}
			if len(loggerConfigMap) == 0 {
				if v, _ := Config().Get(ctx, configNodeKey); !v.IsEmpty() {
					loggerConfigMap = v.Map()
				}
			}
			if len(loggerConfigMap) > 0 {
				if logger, ok := db.GetLogger().(*glog.Logger); ok {
					if err = logger.SetConfigWithMap(loggerConfigMap); err != nil {
						panic(err)
					}
				}
			}
			return db
		} else {
			// The new default may only exist in the file skipped for the original group.
			if group == "" && gerror.Code(err) == gcode.CodeInvalidConfiguration {
				if retryGroup = gdb.GetDefaultGroup(); retryGroup != "" {
					return nil
				}
			}
			panic(err)
		}
	})
	// Retry once with an explicit non-empty name, outside the cache lock.
	if retryGroup != "" {
		return Database(retryGroup)
	}
	return db.(gdb.DB)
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
