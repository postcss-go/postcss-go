// Package nested implements native Sass-style selector nesting and bubbling.
package nested

import (
	"fmt"
	"strings"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/pkg/csssyntax"
)

const Name = "@postcss-go/nested"

func Descriptor() pluginregistry.Descriptor {
	return pluginregistry.Descriptor{Name: Name, Version: "0.1.0", UpstreamPackage: "postcss-nested", UpstreamVersion: "8.0.1", Modes: []string{"native", "staged", "compat"}, Synchronous: true, Defaults: map[string]any{}, Differences: []string{"Sass-style nesting with media/supports/container/layer/starting-style bubbling and document/font-face/keyframes unwrapping; no custom bubble/unwrap options, and @at-root inside a rule is an error."}, Factory: func(map[string]any) (processor.Plugin, error) { return Plugin(), nil }}
}
func Plugin() processor.Plugin {
	// Root runs after every Once hook (so imports are inlined) and before any
	// Rule listener, and runs again if a later plugin dirties the tree.
	return processor.Plugin{Name: Name, Tracked: true, Visitor: processor.Visitor{Root: func(root *ast.Root, res *result.Result) error { return flatten(root, res) }}}
}
func flatten(container ast.Container, res *result.Result) error {
	for _, node := range append([]ast.Node(nil), container.Children()...) {
		if err := res.CheckContext(); err != nil {
			return err
		}
		rule, ok := node.(*ast.Rule)
		if !ok {
			if c, ok := node.(ast.Container); ok {
				if err := flatten(c, res); err != nil {
					return err
				}
			}
			continue
		}
		if !needsFlatten(rule) {
			continue
		}
		output := []ast.Node{}
		segment := ast.NewRule(rule.Selector)
		segment.SetSource(rule.Source())
		segment.Raws = ast.CloneRaws(rule.RawFormattingReadOnly())
		flush := func() {
			if len(segment.Nodes) > 0 {
				output = append(output, segment)
				segment = ast.NewRule(rule.Selector)
				segment.SetSource(rule.Source())
				segment.Raws = ast.CloneRaws(rule.RawFormattingReadOnly())
			}
		}
		for _, child := range append([]ast.Node(nil), rule.Nodes...) {
			if nested, ok := child.(*ast.Rule); ok {
				flush()
				selector, err := csssyntax.Nest(rule.Selector, nested.Selector)
				if err != nil {
					return err
				}
				nested.Selector = selector
				output = append(output, nested)
				continue
			}
			at, isAtRule := child.(*ast.AtRule)
			if isAtRule && strings.EqualFold(at.Name, "at-root") {
				return fmt.Errorf("unsupported nesting construct: @at-root")
			}
			if isAtRule && at.HasBlock() && unwrap(at.Name) {
				flush()
				output = append(output, at)
				continue
			}
			if isAtRule && at.HasBlock() && bubble(at.Name) {
				flush()
				inner := ast.NewRule(rule.Selector)
				inner.SetSource(rule.Source())
				inner.Raws = ast.CloneRaws(rule.RawFormattingReadOnly())
				inner.Append(append([]ast.Node(nil), at.Nodes...)...)
				at.RemoveAll()
				at.Append(inner)
				output = append(output, at)
				continue
			}
			segment.Append(child)
		}
		flush()
		if err := rule.ReplaceWith(output...); err != nil {
			return err
		}
		for _, n := range output {
			if c, ok := n.(ast.Container); ok {
				if _, ok := n.(*ast.Rule); ok {
					continue
				}
				if err := flatten(c, res); err != nil {
					return err
				}
			}
		}
		// Newly expanded nested rules can themselves contain nesting.
		for _, n := range output {
			if r, ok := n.(*ast.Rule); ok && needsFlatten(r) {
				return flatten(container, res)
			}
		}
	}
	return nil
}
func needsFlatten(rule *ast.Rule) bool {
	for _, child := range rule.Nodes {
		switch n := child.(type) {
		case *ast.Rule:
			return true
		case *ast.AtRule:
			// Statement forms such as "@layer a, b;" stay where they are.
			if strings.EqualFold(n.Name, "at-root") || n.HasBlock() && (bubble(n.Name) || unwrap(n.Name)) {
				return true
			}
		}
	}
	return false
}

// unwrap lists at-rules that move out of the parent rule without its selector.
func unwrap(name string) bool {
	switch strings.ToLower(name) {
	case "document", "font-face", "keyframes", "-webkit-keyframes", "-moz-keyframes":
		return true
	}
	return false
}
func bubble(name string) bool {
	return name == "media" || name == "supports" || name == "container" || name == "layer" || name == "starting-style"
}
