// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package dao

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"{{.table.PackageName}}/internal"
	"{{.table.ImportPrefix}}/model/entity"
)

// internal{{.table.NameCaseCamel}}Dao is internal type for wrapping internal DAO implements.
type internal{{.table.NameCaseCamel}}Dao = *internal.{{.table.NameCaseCamel}}Dao

// {{.table.NameCaseCamelLower}}Dao is the data access object for table {{.table.Name}}.
type {{.table.NameCaseCamelLower}}Dao struct {
	internal{{.table.NameCaseCamel}}Dao
}

var (
	// {{.table.NameCaseCamel}} is globally public accessible object for table {{.table.Name}} operations.
	{{.table.NameCaseCamel}} = {{.table.NameCaseCamelLower}}Dao{
		internal.New{{.table.NameCaseCamel}}Dao(),
	}
)

// Create inserts a record into table {{.table.Name}} and returns the last insert id.
func (d {{.table.NameCaseCamelLower}}Dao) Create(ctx context.Context, data g.Map) (int64, error) {
	result, err := d.Ctx(ctx).Data(data).Insert()
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Update updates records in table {{.table.Name}} by where condition and returns the affected rows.
func (d {{.table.NameCaseCamelLower}}Dao) Update(ctx context.Context, where g.Map, data g.Map) (int64, error) {
	result, err := d.Ctx(ctx).Where(where).Data(data).Update()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Delete deletes records from table {{.table.Name}} by where condition and returns the affected rows.
func (d {{.table.NameCaseCamelLower}}Dao) Delete(ctx context.Context, where g.Map) (int64, error) {
	result, err := d.Ctx(ctx).Where(where).Delete()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Get retrieves one record from table {{.table.Name}} by where condition.
func (d {{.table.NameCaseCamelLower}}Dao) Get(ctx context.Context, where g.Map) (*entity.{{.table.NameCaseCamel}}, error) {
	var record entity.{{.table.NameCaseCamel}}
	if err := d.Ctx(ctx).Where(where).Scan(&record); err != nil {
		return nil, err
	}
	return &record, nil
}

// List retrieves records from table {{.table.Name}} with pagination and returns records and total count.
func (d {{.table.NameCaseCamelLower}}Dao) List(
	ctx context.Context, where g.Map, page, size int,
) ([]*entity.{{.table.NameCaseCamel}}, int, error) {
	query := d.Ctx(ctx).Where(where)
	{{range $field := .table.PrimaryKeyFields}}query = query.OrderDesc(d.Columns().{{$field.NameCaseCamel}})
	{{end}}var (
		records []*entity.{{.table.NameCaseCamel}}
		total   int
	)
	if err := query.Page(page, size).ScanAndCount(&records, &total, true); err != nil {
		return nil, 0, err
	}
	return records, total, nil
}
