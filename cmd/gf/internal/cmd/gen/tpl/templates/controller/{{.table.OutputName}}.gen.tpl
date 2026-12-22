package controller

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"{{.table.ImportPrefix}}/service"
)

// {{.table.NameCaseCamel}}Controller provides basic CRUD handlers for table {{.table.Name}}.
type {{.table.NameCaseCamel}}Controller struct {
	svc *service.{{.table.NameCaseCamel}}Service
}

// New{{.table.NameCaseCamel}}Controller creates and returns a new controller instance.
func New{{.table.NameCaseCamel}}Controller() *{{.table.NameCaseCamel}}Controller {
	return &{{.table.NameCaseCamel}}Controller{
		svc: service.New{{.table.NameCaseCamel}}Service(),
	}
}

// Create handles creating a record in table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) Create(ctx context.Context, r *ghttp.Request) {
	result, err := c.svc.Create(ctx, r.GetMap())
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": result})
}

// Update handles updating records in table {{.table.Name}} by the "where" request parameter.
func (c *{{.table.NameCaseCamel}}Controller) Update(ctx context.Context, r *ghttp.Request) {
	result, err := c.svc.Update(ctx, r.Get("where").Map(), r.GetMap())
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": result})
}

// Delete handles deleting records from table {{.table.Name}} by the "where" request parameter.
func (c *{{.table.NameCaseCamel}}Controller) Delete(ctx context.Context, r *ghttp.Request) {
	result, err := c.svc.Delete(ctx, r.Get("where").Map())
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": result})
}

// Get handles retrieving one record from table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) Get(ctx context.Context, r *ghttp.Request) {
	record, err := c.svc.Get(ctx, r.Get("where").Map())
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": record})
}

// List handles retrieving records from table {{.table.Name}}.
func (c *{{.table.NameCaseCamel}}Controller) List(ctx context.Context, r *ghttp.Request) {
	records, err := c.svc.List(ctx, r.Get("where").Map())
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": records})
}
