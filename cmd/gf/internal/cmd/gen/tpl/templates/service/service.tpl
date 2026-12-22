package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// {{.table.NameCaseCamel}}Service provides basic CRUD operations for table {{.table.Name}}.
type {{.table.NameCaseCamel}}Service struct{}

// New{{.table.NameCaseCamel}}Service creates and returns a new service instance.
func New{{.table.NameCaseCamel}}Service() *{{.table.NameCaseCamel}}Service {
	return &{{.table.NameCaseCamel}}Service{}
}

// Model returns the model for table {{.table.Name}}.
func (s *{{.table.NameCaseCamel}}Service) Model(ctx context.Context) *gdb.Model {
	return g.DB().Model("{{.table.Name}}").Ctx(ctx)
}

// Create inserts a record into table {{.table.Name}} and returns the last insert id.
func (s *{{.table.NameCaseCamel}}Service) Create(ctx context.Context, data g.Map) (int64, error) {
	result, err := s.Model(ctx).Data(data).Insert()
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Update updates records in table {{.table.Name}} and returns the affected rows.
func (s *{{.table.NameCaseCamel}}Service) Update(ctx context.Context, where g.Map, data g.Map) (int64, error) {
	result, err := s.Model(ctx).Where(where).Data(data).Update()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Delete removes records from table {{.table.Name}} and returns the affected rows.
func (s *{{.table.NameCaseCamel}}Service) Delete(ctx context.Context, where g.Map) (int64, error) {
	result, err := s.Model(ctx).Where(where).Delete()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Get retrieves one record from table {{.table.Name}}.
func (s *{{.table.NameCaseCamel}}Service) Get(ctx context.Context, where g.Map) (gdb.Record, error) {
	return s.Model(ctx).Where(where).One()
}

// List retrieves records from table {{.table.Name}}.
func (s *{{.table.NameCaseCamel}}Service) List(ctx context.Context, where g.Map) (gdb.Result, error) {
	return s.Model(ctx).Where(where).All()
}
