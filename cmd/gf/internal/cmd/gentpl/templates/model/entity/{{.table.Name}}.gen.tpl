// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity
{{if .table.Imports}}
import (
{{range .table.Imports}}	"{{.}}"
{{end}})
{{end}}
// {{.table.NameCaseCamel}} is the golang structure for table {{.table.Name}}.
type {{.table.NameCaseCamel}} struct {
{{range .table.Fields}}	{{.NameCaseCamel}} {{.LocalType}} {{.Tag}} // {{.Comment}}
{{end}}}
