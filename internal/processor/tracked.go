package processor

import (
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/result"
	"reflect"
	"strings"
)

// walkTracked follows the shared event schedule: all generic listeners precede
// filtered listeners, and event names are captured before callbacks mutate it.
func walkTracked(node ast.Node, res *result.Result, plugins []Plugin) error {
	if err := res.CheckContext(); err != nil {
		return err
	}
	ast.MarkClean(node)
	kind, filter := "", ""
	switch n := node.(type) {
	case *ast.Root:
		kind = "Root"
	case *ast.Document:
		kind = "Document"
	case *ast.Rule:
		kind = "Rule"
	case *ast.AtRule:
		kind = "AtRule"
		filter = strings.ToLower(n.Name)
	case *ast.Declaration:
		kind = "Declaration"
		filter = strings.ToLower(n.Prop)
	case *ast.Comment:
		kind = "Comment"
	}
	run := func(event, filter string) error {
		for _, plugin := range plugins {
			if err := res.CheckContext(); err != nil {
				return err
			}
			res.LastPlugin = plugin.Name
			if err := callTracked(plugin, event, filter, node, res); err != nil {
				return err
			}
			if detached(node) {
				return nil
			}
		}
		return nil
	}
	if err := run(kind, ""); err != nil {
		return err
	}
	if detached(node) {
		return nil
	}
	if filter != "" {
		if err := run(kind, filter); err != nil {
			return err
		}
		if detached(node) {
			return nil
		}
	}
	if container, ok := node.(ast.Container); ok {
		if err := ast.Each(container, func(child ast.Node, _ int) error {
			if ast.IsClean(child) {
				return nil
			}
			return walkTracked(child, res, plugins)
		}); err != nil {
			return err
		}
	}
	if err := run(kind+"Exit", ""); err != nil {
		return err
	}
	if detached(node) {
		return nil
	}
	if filter != "" {
		return run(kind+"Exit", filter)
	}
	return nil
}
func callTracked(plugin Plugin, event, filter string, node ast.Node, res *result.Result) error {
	visitor := reflect.ValueOf(plugin.Visitor)
	invoke := func(fn reflect.Value) error {
		if !fn.IsValid() || fn.IsNil() {
			return nil
		}
		out := fn.Call([]reflect.Value{reflect.ValueOf(node), reflect.ValueOf(res)})
		if !out[0].IsNil() {
			return out[0].Interface().(error)
		}
		return nil
	}
	if filter == "" {
		if err := invoke(visitor.FieldByName(event)); err != nil {
			return err
		}
		if detached(node) {
			return nil
		}
	}
	field := ""
	switch event {
	case "AtRule":
		field = "AtRuleNamed"
	case "AtRuleExit":
		field = "AtRuleExitNamed"
	case "Declaration":
		field = "DeclarationProp"
	case "DeclarationExit":
		field = "DeclarationExitProp"
	}
	if field == "" {
		return nil
	}
	group := visitor.FieldByName(field)
	key := filter
	if key == "" {
		key = "*"
	}
	return invoke(group.MapIndex(reflect.ValueOf(key)))
}
