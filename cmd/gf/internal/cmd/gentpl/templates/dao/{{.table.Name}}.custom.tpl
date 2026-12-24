{{if .table.Sharding}}// =================================================================================
// This file is generated once for customization. You may modify it as needed.
// =================================================================================

package dao

import "github.com/gogf/gf/v2/database/gdb"

// {{.table.NameCaseCamelLower}}ModelHandlers returns the model handlers of table {{.table.Name}}.
func {{.table.NameCaseCamelLower}}ModelHandlers() []gdb.ModelHandler {
	return []gdb.ModelHandler{ {{.table.NameCaseCamelLower}}ShardingHandler }
}

// {{.table.NameCaseCamelLower}}ShardingHandler configures the table sharding of table {{.table.Name}}.
func {{.table.NameCaseCamelLower}}ShardingHandler(m *gdb.Model) *gdb.Model {
	return m.Sharding(gdb.ShardingConfig{
		Table: gdb.ShardingTableConfig{
			Enable: true,
			Prefix: "{{.table.ShardingPrefix}}",
			Rule:   nil,
		},
	})
}
{{end}}