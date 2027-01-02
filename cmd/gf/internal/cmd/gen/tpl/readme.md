# 代码生成器设计文档

## 功能概述
基于数据库表结构，通过自定义模板生成Go代码的工具。

## 功能设计

生成流程：
1. 读取数据库表结构
2. 解析出表结构信息，包括表名、表注释、字段列表
3. 根据规则裁切表数据，生成模板数据
4. 根据模板生成代码

## 命令参数设计

```shell
$ gf gen tpl -h
USAGE
    gf gen tpl [OPTION]

COMMAND
    init    initialize built-in template files

OPTION
    -p, --path                  directory path for generated files
    -l, --link                  database configuration, the same as the ORM configuration of GoFrame
    -t, --tables                generate templates only for given tables, multiple table names separated with ','
    -x, --tablesEx              generate templates excluding given tables, multiple table names separated with ','
    -g, --group                 specifying the configuration group name of database for generated ORM instance,
                                it's not necessary and the default value is "default"
    -f, --prefix                add prefix for all table of specified link/database tables
    -r, --removePrefix          remove specified prefix of the table, multiple prefix separated with ','
    -rf, --removeFieldPrefix    remove specified prefix of the field, multiple prefix separated with ','
    -j, --jsonCase              generated json tag case for model struct, cases are as follows:
                                | Case            | Example            |
                                |---------------- |--------------------|
                                | Camel           | AnyKindOfString    |
                                | CamelLower      | anyKindOfString    | default
                                | Snake           | any_kind_of_string |
                                | SnakeScreaming  | ANY_KIND_OF_STRING |
                                | SnakeFirstUpper | rgb_code_md5       |
                                | Kebab           | any-kind-of-string |
                                | KebabScreaming  | ANY-KIND-OF-STRING |
    -i, --importPrefix          custom import prefix for generated go files
    -tn, --tableNamePattern     regular expression pattern for filtering table names
    -tp, --tplPath              directory path for template files
    -fc, --fileNameCase         generated file name case for table
    -fp, --fileNamePattern      custom output file name pattern rendered as a Go template
    -s, --stdTime               use time.Time from stdlib instead of gtime.Time for generated time/date fields of tables
    -w, --withTime              add created time for auto produced go files
    -n, --gJsonSupport          use gJsonSupport to use *gjson.Json instead of string for generated json fields of
                                tables
    -v, --overwrite             overwrite all template files
    -c, --descriptionTag        add comment to description tag for each field
    -k, --noJsonTag             no json tag will be added for each field
    -m, --noModelComment        no model comment will be added for each field
    -a, --clear                 remove stale files from this template set and configured group (disabled with --link)
    -y, --typeMapping           custom local type mapping for generated struct attributes relevant to fields of table
    -fm, --fieldMapping         custom local type mapping for generated struct attributes relevant to specific fields of
                                table
    -h, --help                  more information about this command

EXAMPLE
    gf gen tpl
    gf gen tpl -l "mysql:root:12345678@tcp(127.0.0.1:3306)/test"
    gf gen tpl -p ./template -g user-center -t user,user_detail,user_login
    gf gen tpl -r user_

CONFIGURATION SUPPORT
    Options are also supported by configuration file.
    It's suggested using configuration file instead of command line arguments making producing.
    The configuration node name is "gfcli.gen.tpl", which also supports multiple databases, for example(config.yaml):
    gfcli:
      gen:
        tpl:
        - link:     "mysql:root:12345678@tcp(127.0.0.1:3306)/test"
          tables:   "order,products"
          jsonCase: "CamelLower"
        - link:   "mysql:root:12345678@tcp(127.0.0.1:3306)/primary"
          path:   "./my-app"
          prefix: "primary_"
          tables: "user, userDetail"
          typeMapping:
            decimal:
              type:   decimal.Decimal
              import: github.com/shopspring/decimal
            numeric:
              type: string
          fieldMapping:
            table_name.field_name:
              type:   decimal.Decimal
              import: github.com/shopspring/decimal
```

## 自定义生成文件名

默认情况下，每个模板都会为每张表生成名为 `<输出表名>.go` 的文件，其中输出表名由 `prefix`/`removePrefix` 调整。可通过以下方式自定义生成文件名：

### 1. `fileNameCase`

对输出表名进行命名转换，支持 `Camel`、`CamelLower`、`Snake`、`SnakeScreaming`、`SnakeFirstUpper`、`Kebab`、`KebabScreaming`；未配置时保持经 `prefix`/`removePrefix` 调整后的原始表名不变。

```yaml
gfcli:
  gen:
    tpl:
      fileNameCase: "CamelLower"
```

例如表名 `table_user` 生成的文件名为 `tableUser.go`。

### 2. `fileNamePattern`

使用 Go 模板自定义完整文件名，支持在命令行或配置文件中设置。可用模板数据：

| 变量 | 说明 |
|------|------|
| `table` / `tables` | 当前表 / 全部表的元数据 |
| `tagInput` | 标签构建输入 |
| `tpl.Name` | 当前模板文件名（不含 `.tpl` 后缀） |
| `tpl.FileName` | 当前模板文件名（含 `.tpl` 后缀） |
| `tpl.RelativePath` | 当前模板所在目录相对 `tplPath` 的路径 |

渲染结果未以 `.go` 结尾时会自动补齐 `.go`；结果为空或包含路径分隔符、`.`、`..` 时返回错误，模板解析失败也会返回错误。文件名优先级为：`fileNamePattern` > 模板文件名表达式 > `fileNameCase`/默认表名。同一次生成中如果多个模板或表产生相同输出路径，命令会返回重名错误，不会静默覆盖已有结果。

```yaml
gfcli:
  gen:
    tpl:
      # 同一目录下的多个模板生成不同文件名
      fileNamePattern: "{{.table.OutputName}}_{{.tpl.Name}}.go"
```

例如模板目录：

```text
templates/
  controller/
    list.tpl
    detail.tpl
```

表 `table_user` 会生成：

```text
output/controller/table_user_list.go
output/controller/table_user_detail.go
```

也可以按常见 CRUD 命名约定定义，或生成 `table_user.gen.go` 这种文件名：

```yaml
gfcli:
  gen:
    tpl:
      fileNamePattern: "{{.table.OutputName}}_{{.tpl.Name}}_generated.go"
      # 生成 table_user.gen.go
      # fileNamePattern: "{{.table.OutputName}}.gen.go"
```

命令行示例：

```bash
gf gen tpl -tp ./templates -p ./output -t table_user -fc CamelLower -fp '{{.table.OutputName}}_{{.tpl.Name}}.go'
```

### 3. 模板文件名表达式（自定义后缀）

模板文件名本身也可以写成 Go 模板表达式，渲染结果作为输出文件名的基础名称，例如：

```text
templates/
  model/entity/
    entity.tpl
    {{.table.OutputName}}.gen.tpl
```

执行生成后：

```text
output/model/entity/table_user.go
output/model/entity/table_user.gen.go
```

普通模板文件名（不含 `{{`/`}}` 的文件名）仍保持默认的 `<输出表名>.go` 命名。模板文件名表达式同样支持 `table`、`tables`、`tagInput`、`tpl` 数据，未以 `.go` 结尾时会自动补齐 `.go`。`gf gen tpl init` 生成的内置模板统一使用 `{{.table.OutputName}}.gen.tpl`，因此默认输出带 `.gen.go` 后缀。

如果渲染结果为空、模板语法错误、包含 `/` 或 `\`，或者结果是 `.`、`..`，命令会直接返回错误并停止生成，不会写出非法文件名。同时配置 `fileNamePattern` 时，`fileNamePattern` 优先于模板文件名表达式。

## 一键生成内置模板

使用 `gf gen tpl init` 可以将内置的基础模板与 CRUD 示例模板写入 `tplPath`（未指定时默认 `./templates`）：

```bash
# 生成到默认 ./templates
gf gen tpl init

# 生成到指定目录
gf gen tpl init -tp ./templates

# 覆盖已存在的模板文件
gf gen tpl init -tp ./templates -f
```

已有模板文件默认会被跳过，避免覆盖用户修改；使用 `-f`/`--force` 时才会覆盖。内置模板包含：

```text
templates/
  controller/{{.table.OutputName}}.gen.tpl
  dao/{{.table.OutputName}}.gen.tpl
  dao/internal/{{.table.OutputName}}.gen.tpl
  model/do/{{.table.OutputName}}.gen.tpl
  model/entity/{{.table.OutputName}}.gen.tpl
```

内置模板文件名均为 `{{.table.OutputName}}.gen.tpl`，因此默认生成 `table_user.gen.go` 这类文件。内置 CRUD 模板不使用 `service` 层，遵循 `controller -> dao -> model` 分层：

- `controller`：只解析 HTTP 请求参数、校验主键/分页参数、调用 `dao` 并写回响应，不直接执行数据库查询。
- `dao` / `dao/internal`：`dao` 模板提供 `Create`、`Update`、`Delete`、`Get`、`List` 数据访问方法，封装表名、字段与 `g.DB()` 访问，是唯一直接获取数据库对象的层。
- `model/do` 与 `model/entity`：分别用于写入数据与查询结果映射。

内置 `controller` 与 `dao` 模板通过 `{{.table.ImportPrefix}}` 拼接 `dao`、`model/entity` 的导入路径，因此使用内置 CRUD 模板时需传入 `importPrefix`。

内置 CRUD 模板同时提供服务端分页与查询能力：

- `Get` / `Update` / `Delete`：从请求参数读取表主键作为查询条件，支持联合主键；无主键表回退读取 `where` 请求参数。`Update` 会自动从更新数据中移除主键字段。
- `List`：支持 `page`（默认 `1`）、`size`（默认 `10`，最大 `100`）分页参数，并可将表中字段作为请求参数进行等值筛选；返回 `data.list`、`data.total`、`data.page`、`data.size`，默认按主键倒序排列。

内置模板生成的 `dao` 文件头标记为 `DO NOT EDIT`，如需扩展 DAO 方法，请在 `dao` 同包下新建独立的 `.go` 文件维护，不要直接修改生成文件。

初始化后可按需调整模板内容，再执行：

```bash
gf gen tpl -tp ./templates -p ./internal -l "mysql:root:12345678@tcp(127.0.0.1:3306)/test" -t table_user -i github.com/example/project/internal
```

注意：`gf gen service` 命令已标记废弃，内置 CRUD 模板不依赖该命令，也不生成 `service` 层；如果项目仍保留自己的 `service` 分层，可按项目规范自行调整模板。



## 表结构信息
### 表信息
1. 表名
2. 表注释
3. 字段列表

### 字段信息
1. 字段名
2. 类型
3. 对应的 go 类型
4. 是否主键
5. 是否唯一键
6. 备注
7. 默认值
8. 是否自增

