// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file provides the unified resolution and dispatch of validation rules.

package gvalid

import (
	"context"
	"reflect"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/util/gvalid/internal/builtin"
)

// ruleEntry is a resolved validation rule, either a custom rule function or a builtin rule.
type ruleEntry struct {
	message string       // Default message of the builtin rule with the same name, if any.
	custom  RuleFunc     // Custom rule function, non-nil for custom rules.
	builtin builtin.Rule // Builtin rule, non-nil for builtin rules.
}

// ruleInput is the unified input passed to a resolved rule.
type ruleInput struct {
	ctx             context.Context
	ruleItem        string
	ruleKey         string
	rulePattern     string
	field           string
	valueType       reflect.Type
	value           *gvar.Var
	data            *gvar.Var
	message         string
	caseInsensitive bool
}

// builtinRuleEntries stores a read-only snapshot of the built-in rules and their default
// messages, collected once at package initialization.
var builtinRuleEntries = func() map[string]ruleEntry {
	rules := builtin.AllRules()
	entries := make(map[string]ruleEntry, len(rules))
	for _, rule := range rules {
		entries[rule.Name()] = ruleEntry{
			message: rule.Message(),
			builtin: rule,
		}
	}
	return entries
}()

// resolveRule retrieves the rule for `name`. Custom rules of the current Validator
// take precedence over globally registered custom rules, which take precedence over
// builtin rules. A custom rule that overrides a builtin rule keeps the builtin
// default message.
func (v *Validator) resolveRule(name string) (ruleEntry, bool) {
	builtinEntry, hasBuiltin := builtinRuleEntries[name]
	ruleFunc := v.ruleFuncMap[name]
	if ruleFunc == nil {
		ruleFunc = customRuleFuncMap[name]
	}
	if ruleFunc != nil {
		return ruleEntry{message: builtinEntry.message, custom: ruleFunc}, true
	}
	if hasBuiltin {
		return builtinEntry, true
	}
	return ruleEntry{}, false
}

// run executes the rule with the given input.
func (e ruleEntry) run(in ruleInput) error {
	if e.custom != nil {
		return e.custom(in.ctx, RuleFuncInput{
			Rule:      in.ruleItem,
			Message:   in.message,
			Field:     in.field,
			ValueType: in.valueType,
			Value:     in.value,
			Data:      in.data,
		})
	}
	return e.builtin.Run(builtin.RunInput{
		RuleKey:     in.ruleKey,
		RulePattern: in.rulePattern,
		Field:       in.field,
		ValueType:   in.valueType,
		Value:       in.value,
		Data:        in.data,
		Message:     in.message,
		Option: builtin.RunOption{
			CaseInsensitive: in.caseInsensitive,
		},
	})
}
