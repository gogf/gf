// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package converter

import (
	"reflect"

	"github.com/gogf/gf/v2/internal/empty"
	"github.com/gogf/gf/v2/internal/json"
	"github.com/gogf/gf/v2/internal/reflection"
	"github.com/gogf/gf/v2/util/gconv/internal/localinterface"
)

// SliceOption is the option for Slice type converting.
type SliceOption struct {
	// ContinueOnError specifies whether to continue converting the next element
	// if one element converting fails.
	ContinueOnError bool
}

func (c *Converter) getSliceOption(option ...SliceOption) SliceOption {
	if len(option) > 0 {
		return option[0]
	}
	return SliceOption{}
}

// SliceAny converts `any` to []any.
func (c *Converter) SliceAny(anyInput any, _ ...SliceOption) ([]any, error) {
	if empty.IsNil(anyInput) {
		return nil, nil
	}
	var (
		err   error
		array []any
	)
	switch value := anyInput.(type) {
	case []any:
		array = value
	case []string:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []int:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []int8:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []int16:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []int32:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []int64:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []uint:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []uint8:
		if json.Valid(value) {
			if err = json.UnmarshalUseNumber(value, &array); array != nil {
				return array, err
			}
		}
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case string:
		byteValue := []byte(value)
		if json.Valid(byteValue) {
			if err = json.UnmarshalUseNumber(byteValue, &array); array != nil {
				return array, err
			}
		}

	case []uint16:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []uint32:
		if len(value) > 0 {
			array = make([]any, len(value))
			for k, v := range value {
				array[k] = v
			}
		}
	case []uint64:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []bool:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []float32:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	case []float64:
		array = make([]any, len(value))
		for k, v := range value {
			array[k] = v
		}
	}
	if array != nil {
		return array, err
	}
	if v, ok := anyInput.(localinterface.IInterfaces); ok {
		return v.Interfaces(), err
	}

	// Not a common type, it then uses reflection for conversion.
	originValueAndKind := reflection.OriginValueAndKind(anyInput)
	switch originValueAndKind.OriginKind {
	case reflect.Slice, reflect.Array:
		var (
			length = originValueAndKind.OriginValue.Len()
			slice  = make([]any, length)
		)
		for i := range length {
			slice[i] = originValueAndKind.OriginValue.Index(i).Interface()
		}
		return slice, err

	default:
		return []any{anyInput}, err
	}
}
