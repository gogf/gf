package controller

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"{{.table.ImportPrefix}}/dao"
	"{{.table.ImportPrefix}}/model/entity"
)

{{$primaryKeys := .table.PrimaryKeyFields}}
// {{.table.NameCaseCamel}}Controller provides CRUD handlers for table {{.table.Name}}.
type {{.table.NameCaseCamel}}Controller struct{}

// New{{.table.NameCaseCamel}}Controller creates and returns a new controller instance.
func New{{.table.NameCaseCamel}}Controller() *{{.table.NameCaseCamel}}Controller {
	return &{{.table.NameCaseCamel}}Controller{}
}

{{if $primaryKeys}}// get{{.table.NameCaseCamel}}Where builds the primary key condition from request parameters.
func get{{.table.NameCaseCamel}}Where(r *ghttp.Request) (g.Map, error) {
	where := g.Map{}
	{{range $field := $primaryKeys}}if r.Get("{{$field.Name}}").IsEmpty() {
		return nil, gerror.New("primary key field {{$field.Name}} is required")
	}
	where["{{$field.Name}}"] = r.Get("{{$field.Name}}").String()
	{{end}}return where, nil
}
{{else}}// get{{.table.NameCaseCamel}}Where reads conditions from the "where" request parameter.
func get{{.table.NameCaseCamel}}Where(r *ghttp.Request) (g.Map, error) {
	where := r.Get("where").Map()
	if len(where) == 0 {
		return nil, gerror.New("where parameter is required")
	}
	return where, nil
}
{{end}}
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

// Update handles updating records in table {{.table.Name}} by primary key.
func (c *{{.table.NameCaseCamel}}Controller) Update(ctx context.Context, r *ghttp.Request) {
	where, err := get{{.table.NameCaseCamel}}Where(r)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	data := r.GetMap()
	{{range $field := $primaryKeys}}delete(data, "{{$field.Name}}")
	{{end}}result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Data(data).Update()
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

// Delete handles deleting records from table {{.table.Name}} by primary key.
func (c *{{.table.NameCaseCamel}}Controller) Delete(ctx context.Context, r *ghttp.Request) {
	where, err := get{{.table.NameCaseCamel}}Where(r)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	result, err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Delete()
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

// Get handles retrieving one record from table {{.table.Name}} by primary key.
func (c *{{.table.NameCaseCamel}}Controller) Get(ctx context.Context, r *ghttp.Request) {
	where, err := get{{.table.NameCaseCamel}}Where(r)
	if err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	var record entity.{{.table.NameCaseCamel}}
	if err := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where).Scan(&record); err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{"code": 0, "data": record})
}

// List handles retrieving records from table {{.table.Name}} with pagination and field filters.
func (c *{{.table.NameCaseCamel}}Controller) List(ctx context.Context, r *ghttp.Request) {
	page := r.GetQuery("page", 1).Int()
	size := r.GetQuery("size", 10).Int()
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	where := g.Map{}
	for _, field := range []string{
		{{range $i,$field := .table.Fields}}{{if $i}}, {{end}}"{{$field.Name}}"{{end}},
	} {
		value := r.GetQuery(field)
		if value.IsEmpty() {
			continue
		}
		where[field] = value.String()
	}
	query := dao.{{.table.NameCaseCamel}}.Ctx(ctx).Where(where)
	{{range $field := $primaryKeys}}query = query.OrderDesc(dao.{{$.table.NameCaseCamel}}.Columns().{{$field.NameCaseCamel}})
	{{end}}var (
		records []*entity.{{.table.NameCaseCamel}}
		total   int
	)
	if err := query.Page(page, size).ScanAndCount(&records, &total, true); err != nil {
		r.Response.WriteJson(g.Map{"code": -1, "message": err.Error()})
		return
	}
	r.Response.WriteJson(g.Map{
		"code": 0,
		"data": g.Map{
			"list":  records,
			"total": total,
			"page":  page,
			"size":  size,
		},
	})
}
