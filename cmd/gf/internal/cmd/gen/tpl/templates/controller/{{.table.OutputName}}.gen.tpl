package controller

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"{{.table.ImportPrefix}}/dao"
	"{{.table.ImportPrefix}}/model/entity"
)

// {{.table.NameCaseCamel}}Controller provides basic CRUD handlers for table {{.table.Name}}.
type {{.table.NameCaseCamel}}Controller struct{}

// New{{.table.NameCaseCamel}}Controller creates and returns a new controller instance.
func New{{.table.NameCaseCamel}}Controller() *{{.table.NameCaseCamel}}Controller {
	return &{{.table.NameCaseCamel}}Controller{}
}

// Create handles creating a record in table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) Create(ctx context.Context, r *ghttp.Request) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Data(r.GetMap()).Insert()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": id})
}

// Update handles updating records in table {{.table.Name}} by the "where" request parameter.
func (c *{{.table.NameCaseCamel}}Controller) Update(ctx context.Context, r *ghttp.Request) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(r.Get("where").Map()).Data(r.GetMap()).Update()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	rows, err := result.RowsAffected()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": rows})
}

// Delete handles deleting records from table {{.table.Name}} by the "where" request parameter.
func (c *{{.table.NameCaseCamel}}Controller) Delete(ctx context.Context, r *ghttp.Request) {
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(r.Get("where").Map()).Delete()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	rows, err := result.RowsAffected()
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": rows})
}

// Get handles retrieving one record from table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) Get(ctx context.Context, r *ghttp.Request) {
	var record entity.{{.table.NameCaseCamel}}
	if err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(r.Get("where").Map()).Scan(&record); err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": record})
}

// List handles retrieving records from table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) List(ctx context.Context, r *ghttp.Request) {
	var records []*entity.{{.table.NameCaseCamel}}
	if err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(r.Get("where").Map()).Scan(&records); err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": records})
}
