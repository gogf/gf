// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package dao

import (
	"{{.table.ImportPrefix}}/dao/internal"
)

// {{.table.NameCaseCamelLower}}Dao is the data access object for table {{.table.Name}}.
type {{.table.NameCaseCamelLower}}Dao struct {
	*internal.{{.table.NameCaseCamel}}Dao
}

var (
	// {{.table.NameCaseCamel}} is a globally accessible object for table {{.table.Name}} operations.
	{{.table.NameCaseCamel}} = {{.table.NameCaseCamelLower}}Dao{internal.New{{.table.NameCaseCamel}}Dao({{if .table.Sharding}}{{.table.NameCaseCamelLower}}ModelHandlers()...{{end}})}
)
