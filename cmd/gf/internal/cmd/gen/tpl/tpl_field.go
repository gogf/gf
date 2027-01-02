// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file defines table field metadata, local type resolution and struct tag generation.
package tpl

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/text/gregex"
	"github.com/gogf/gf/v2/text/gstr"
)

// TableField description
type TableField struct {
	gdb.TableField
	LocalType  string
	JsonCase   string
	CustomTags map[string]string // 自定义标签
}

// IsPrimaryKey reports whether the field is part of the primary key.
func (f *TableField) IsPrimaryKey() bool {
	return strings.EqualFold(f.Key, "PRI")
}

type TableFields []*TableField

// Len returns the length of TableFields slice
func (s TableFields) Len() int { return len(s) }

// Swap swaps the elements with indexes i and j
func (s TableFields) Swap(i, j int) { s[i], s[j] = s[j], s[i] }

// Less reports whether the element with index i should sort before the element with index j
func (s TableFields) Less(i, j int) bool {
	return strings.Compare(s[i].Name, s[j].Name) < 0
}

// Input holds options used when resolving table field metadata.
type Input struct {
	TableName    string
	StdTime      bool
	GJsonSupport bool
	TypeMapping  map[string]CustomAttributeType
	FieldMapping map[string]CustomAttributeType
}

// findFieldMapping looks up field mapping by "<table>.<field>" first, then falls back
// to the legacy "<field>" key for backward compatibility.
func findFieldMapping(
	mapping map[string]CustomAttributeType, tableName, fieldName string,
) (CustomAttributeType, bool) {
	if len(mapping) == 0 {
		return CustomAttributeType{}, false
	}
	if tableName != "" {
		if item, ok := mapping[tableName+"."+fieldName]; ok {
			return item, true
		}
	}
	item, ok := mapping[fieldName]
	return item, ok
}

// GetLocalTypeName description
//
// createTime: 2023-10-25 15:43:06
//
// author: hailaz
func (f *TableField) GetLocalTypeName(ctx context.Context, db gdb.DB, in Input) (appendImport string) {
	var (
		err              error
		localTypeName    gdb.LocalType
		localTypeNameStr string
	)
	if in.TypeMapping != nil && len(in.TypeMapping) > 0 {
		var (
			tryTypeName string
		)
		tryTypeMatch, _ := gregex.MatchString(`(.+?)\((.+)\)`, f.Type)
		if len(tryTypeMatch) == 3 {
			tryTypeName = gstr.Trim(tryTypeMatch[1])
		} else {
			tryTypeName = gstr.Split(f.Type, " ")[0]
		}
		if tryTypeName != "" {
			if typeMapping, ok := in.TypeMapping[strings.ToLower(tryTypeName)]; ok {
				localTypeNameStr = typeMapping.Type
				appendImport = typeMapping.Import
			}
		}
	}

	if localTypeNameStr == "" {
		localTypeName, err = db.CheckLocalTypeForField(ctx, f.Type, nil)
		if err != nil {
			panic(err)
		}
		localTypeNameStr = string(localTypeName)
		switch localTypeName {
		case gdb.LocalTypeDate, gdb.LocalTypeDatetime:
			if in.StdTime {
				localTypeNameStr = "time.Time"
			} else {
				localTypeNameStr = "*gtime.Time"
				appendImport = "github.com/gogf/gf/v2/os/gtime"
			}

		case gdb.LocalTypeInt64Bytes:
			localTypeNameStr = "int64"

		case gdb.LocalTypeUint64Bytes:
			localTypeNameStr = "uint64"

		// Special type handle.
		case gdb.LocalTypeJson, gdb.LocalTypeJsonb:
			if in.GJsonSupport {
				localTypeNameStr = "*gjson.Json"
				appendImport = "github.com/gogf/gf/v2/encoding/gjson"
			} else {
				localTypeNameStr = "string"
			}
		}
	}

	// Check field-specific mapping (overrides type mapping).
	if typeMapping, ok := findFieldMapping(in.FieldMapping, in.TableName, f.Name); ok {
		if typeMapping.Type != "" {
			localTypeNameStr = typeMapping.Type
			appendImport = typeMapping.Import
		}
	}

	f.LocalType = localTypeNameStr
	return
}

// NameJsonCase description
//
// createTime: 2025-01-25 15:27:01
func (f *TableField) NameJsonCase() string {
	return gstr.CaseConvert(f.Name, gstr.CaseTypeMatch(f.JsonCase))
}

// NameCaseConvert 字段名转换
func (f *TableField) NameCaseConvert(caseName string) string {
	return gstr.CaseConvert(f.Name, gstr.CaseTypeMatch(caseName))
}

// NameCaseCamel returns the field name in camel case format
func (f *TableField) NameCaseCamel() string {
	return gstr.CaseCamel(f.Name)
}

// NameCaseCamelLower returns the field name in lower camel case format
func (f *TableField) NameCaseCamelLower() string {
	return gstr.CaseCamelLower(f.Name)
}

// NameCaseSnake returns the field name in snake case format
func (f *TableField) NameCaseSnake() string {
	return gstr.CaseSnake(f.Name)
}

// NameCaseKebabScreaming returns the field name in screaming kebab case format
func (f *TableField) NameCaseKebabScreaming() string {
	return gstr.CaseKebabScreaming(f.Name)
}

// IsNullable returns whether the field is nullable
func (f *TableField) IsNullable() bool {
	return f.Null
}

// JsonTag generates json tag for the field
func (f *TableField) JsonTag(omitempty bool, omitemptyAuto bool) string {
	if f.CustomTags != nil {
		if jsonTag, ok := f.CustomTags["json"]; ok {
			return jsonTag
		}
	}

	name := f.NameJsonCase()
	if omitempty || (omitemptyAuto && f.IsNullable()) {
		return name + ",omitempty"
	}
	return name
}

// OrmTag generates orm tag for the field
func (f *TableField) OrmTag() string {
	if f.CustomTags != nil {
		if ormTag, ok := f.CustomTags["orm"]; ok {
			return ormTag
		}
	}
	return f.Name
}

// DescriptionTag generates description tag for the field
func (f *TableField) DescriptionTag() string {
	if f.CustomTags != nil {
		if descTag, ok := f.CustomTags["description"]; ok {
			return descTag
		}
	}
	// 转义双引号
	comment := strings.ReplaceAll(f.Comment, `"`, `\"`)
	return comment
}

// CustomTag returns custom tag value by name
func (f *TableField) CustomTag(name string) string {
	if f.CustomTags == nil {
		return ""
	}
	return f.CustomTags[name]
}

// BuildTags builds all tags for the field
func (f *TableField) BuildTags(in TagBuildInput) string {
	var tags []string

	// JSON tag
	if !in.NoJsonTag {
		jsonValue := f.JsonTag(in.JsonOmitempty, in.JsonOmitemptyAuto)
		tags = append(tags, "json:"+strconv.Quote(jsonValue))
	}

	// ORM tag
	if in.WithOrmTag {
		ormValue := f.OrmTag()
		tags = append(tags, "orm:"+strconv.Quote(ormValue))
	}

	// Description tag
	if in.DescriptionTag {
		// DescriptionTag already escapes quotes for templates. Quote the raw value once here.
		descValue, ok := f.CustomTags["description"]
		if !ok {
			descValue = f.Comment
		}
		tags = append(tags, "description:"+strconv.Quote(descValue))
	}

	// Custom tags from CustomTags map
	if f.CustomTags != nil {
		// 按字母顺序遍历,确保输出稳定
		var keys []string
		for k := range f.CustomTags {
			// 跳过已处理的标准标签
			if k == "json" || k == "orm" || k == "description" {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			v := f.CustomTags[k]
			tags = append(tags, fmt.Sprintf("%s:%s", k, strconv.Quote(v)))
		}
	}

	if len(tags) == 0 {
		return ""
	}

	text := strings.Join(tags, " ")
	// A backtick cannot be expressed inside a raw Go string literal.
	if strings.Contains(text, "`") {
		return strconv.Quote(text)
	}
	return "`" + text + "`"
}

// TagBuildInput for building tags
type TagBuildInput struct {
	NoJsonTag         bool
	JsonOmitempty     bool
	JsonOmitemptyAuto bool
	WithOrmTag        bool
	DescriptionTag    bool
}
