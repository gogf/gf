package service

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"

	"{{.table.ImportPrefix}}/dao"
	"{{.table.ImportPrefix}}/model/entity"
)

// {{.table.NameCaseCamel}}Service provides basic CRUD operations for table {{.table.Name}}.
type {{.table.NameCaseCamel}}Service struct{}

// New{{.table.NameCaseCamel}}Service creates and returns a new service instance.
func New{{.table.NameCaseCamel}}Service() *{{.table.NameCaseCamel}}Service {
	return &{{.table.NameCaseCamel}}Service{}
}

// Create inserts a record into table {{.table.Name}} via the DAO and returns the last insert id.
func (s *{{.table.NameCaseCamel}}Service) Create(ctx context.Context, data g.Map) (int64, error) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Data(data).Insert()
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Update updates records in table {{.table.Name}} via the DAO and returns the affected rows.
func (s *{{.table.NameCaseCamel}}Service) Update(ctx context.Context, where g.Map, data g.Map) (int64, error) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Data(data).Update()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Delete removes records from table {{.table.Name}} via the DAO and returns the affected rows.
func (s *{{.table.NameCaseCamel}}Service) Delete(ctx context.Context, where g.Map) (int64, error) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Delete()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Get retrieves one record from table {{.table.Name}} via the DAO.
func (s *{{.table.NameCaseCamel}}Service) Get(ctx context.Context, where g.Map) (*entity.{{.table.NameCaseCamel}}, error) {
	var record entity.{{.table.NameCaseCamel}}
	if err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Scan(&record); err != nil {
		return nil, err
	}
	return &record, nil
}

// List retrieves records from table {{.table.Name}} via the DAO.
func (s *{{.table.NameCaseCamel}}Service) List(ctx context.Context, where g.Map) ([]*entity.{{.table.NameCaseCamel}}, error) {
	var records []*entity.{{.table.NameCaseCamel}}
	if err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Scan(&records); err != nil {
		return nil, err
	}
	return records, nil
}
