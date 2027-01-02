// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
)

// {{.table.NameCaseCamel}} is the golang structure of table {{.table.Name}} for DAO operations like Where/Data.
type {{.table.NameCaseCamel}} struct {
	g.Meta `orm:"table:{{.table.Name}}, do:true"`
{{range .table.Fields}}	{{.NameCaseCamel}} any `orm:"{{.Name}}"` // {{.Comment}}
{{end}}}
