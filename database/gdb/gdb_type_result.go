// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package gdb

import (
	"database/sql"
	"math"
	"reflect"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/empty"
	"github.com/gogf/gf/v2/internal/reflection"
	"github.com/gogf/gf/v2/util/gconv"
)

// IsEmpty checks and returns whether `r` is empty.
func (r Result) IsEmpty() bool {
	return r == nil || r.Len() == 0
}

// Len returns the length of result list.
func (r Result) Len() int {
	return len(r)
}

// Size is alias of function Len.
func (r Result) Size() int {
	return r.Len()
}

// Chunk splits a Result into multiple Results,
// the size of each array is determined by `size`.
// The last chunk may contain less than size elements.
func (r Result) Chunk(size int) []Result {
	if size < 1 {
		return nil
	}
	length := len(r)
	chunks := int(math.Ceil(float64(length) / float64(size)))
	var n []Result
	for i, end := 0, 0; chunks > 0; chunks-- {
		end = (i + 1) * size
		if end > length {
			end = length
		}
		n = append(n, r[i*size:end])
		i++
	}
	return n
}

// Json converts `r` to JSON format content.
func (r Result) Json() string {
	content, _ := gjson.New(r.List()).ToJsonString()
	return content
}

// Xml converts `r` to XML format content.
func (r Result) Xml(rootTag ...string) string {
	content, _ := gjson.New(r.List()).ToXmlString(rootTag...)
	return content
}

// List converts `r` to a List.
func (r Result) List() List {
	list := make(List, len(r))
	for k, v := range r {
		list[k] = v.Map()
	}
	return list
}

// Array retrieves and returns specified column values as slice.
// The parameter `field` is optional is the column field is only one.
// The default `field` is the first field name of the first item in `Result` if parameter `field` is not given.
func (r Result) Array(field ...string) Array {
	array := make(Array, len(r))
	if len(r) == 0 {
		return array
	}
	key := ""
	if len(field) > 0 && field[0] != "" {
		key = field[0]
	} else {
		for k := range r[0] {
			key = k
			break
		}
	}
	for k, v := range r {
		array[k] = v[key]
	}
	return array
}

// MapKeyValue converts `r` to a map[string]Value of which key is specified by `key`.
// Note that the item value may be type of slice.
func (r Result) MapKeyValue(key string) map[string]Value {
	var (
		s              string
		tempMap        = make(map[string][]any, len(r))
		hasMultiValues bool
	)
	for _, item := range r {
		if k, ok := item[key]; ok {
			s = k.String()
			tempMap[s] = append(tempMap[s], item)
			if len(tempMap[s]) > 1 {
				hasMultiValues = true
			}
		}
	}
	m := make(map[string]Value, len(tempMap))
	for k, v := range tempMap {
		if hasMultiValues {
			m[k] = gvar.New(v)
		} else {
			m[k] = gvar.New(v[0])
		}
	}
	return m
}

// MapKeyStr converts `r` to a map[string]Map of which key is specified by `key`.
func (r Result) MapKeyStr(key string) map[string]Map {
	m := make(map[string]Map, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.String()] = item.Map()
		}
	}
	return m
}

// MapKeyInt converts `r` to a map[int]Map of which key is specified by `key`.
func (r Result) MapKeyInt(key string) map[int]Map {
	m := make(map[int]Map, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.Int()] = item.Map()
		}
	}
	return m
}

// MapKeyUint converts `r` to a map[uint]Map of which key is specified by `key`.
func (r Result) MapKeyUint(key string) map[uint]Map {
	m := make(map[uint]Map, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.Uint()] = item.Map()
		}
	}
	return m
}

// RecordKeyStr converts `r` to a map[string]Record of which key is specified by `key`.
func (r Result) RecordKeyStr(key string) map[string]Record {
	m := make(map[string]Record, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.String()] = item
		}
	}
	return m
}

// RecordKeyInt converts `r` to a map[int]Record of which key is specified by `key`.
func (r Result) RecordKeyInt(key string) map[int]Record {
	m := make(map[int]Record, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.Int()] = item
		}
	}
	return m
}

// RecordKeyUint converts `r` to a map[uint]Record of which key is specified by `key`.
func (r Result) RecordKeyUint(key string) map[uint]Record {
	m := make(map[uint]Record, len(r))
	for _, item := range r {
		if v, ok := item[key]; ok {
			m[v.Uint()] = item
		}
	}
	return m
}

// Structs converts `r` to struct slice.
// Note that the parameter `pointer` should be type of *[]struct/*[]*struct.
// It also accepts *[]map/*[]*map, which are filled with the same values as List.
// It returns an error for slices of builtin types such as *[]int and *[]string,
// as a record cannot be converted to a single value; use Array for one column.
func (r Result) Structs(pointer any) (err error) {
	var elemType reflect.Type
	if reflectInfo := reflection.OriginTypeAndKind(pointer); reflectInfo.OriginKind == reflect.Slice {
		elemType = reflectInfo.OriginType.Elem()
		if elemType.Kind() == reflect.Pointer {
			elemType = elemType.Elem()
		}
		// Converting a record to a builtin type such as int or string fails,
		// and ContinueOnError would leave every element zero, or set it to
		// the record JSON for string. This is checked before the empty result,
		// so that the error does not depend on whether records are found.
		// Named types are not checked, as they may convert records with
		// UnmarshalValue or with a converter registered to GetConverter.
		// The check removes every pointer level, so that *[]**int is refused
		// and *[]**struct is not.
		switch elemInfo := reflection.OriginTypeAndKind(elemType); elemInfo.OriginKind {
		case reflect.Struct, reflect.Map:
			// Converted from records.
		default:
			if elemInfo.OriginType.PkgPath() == "" {
				return gerror.NewCodef(
					gcode.CodeInvalidParameter,
					`element of parameter "pointer" should be type of struct/*struct/map/*map, but got "%s"; `+
						`use Array to retrieve the values of a single column`,
					reflectInfo.OriginType.Elem(),
				)
			}
		}
	}
	// If the result is empty and the target pointer is not empty, it returns error.
	if r.IsEmpty() {
		if !empty.IsEmpty(pointer, true) {
			return sql.ErrNoRows
		}
		return nil
	}
	// Struct converting does not fill map elements, so map slices are
	// converted from List instead.
	if elemType != nil && elemType.Kind() == reflect.Map {
		return converter.Scan(r.List(), pointer, gconv.ScanOption{ContinueOnError: true})
	}
	var (
		sliceOption  = gconv.SliceOption{ContinueOnError: true}
		structOption = gconv.StructOption{
			PriorityTag:     OrmTagForStruct,
			ContinueOnError: true,
		}
	)
	return converter.Structs(r, pointer, gconv.StructsOption{
		SliceOption:  sliceOption,
		StructOption: structOption,
	})
}
