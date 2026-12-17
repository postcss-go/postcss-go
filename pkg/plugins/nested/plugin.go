// Package nested implements native Sass-style selector nesting and bubbling.
package nested

import (
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/pkg/csssyntax"
)

const Name = "@postcss-go/nested"

func Descriptor() pluginregistry.Descriptor {
	return pluginregistry.Descriptor{Name: Name, Version: "0.1.0", UpstreamPackage: "postcss-nested", UpstreamVersion: "8.0.1", Modes: []string{"native", "staged", "compat"}, Synchronous: true, Defaults: map[string]any{}, Differences: []string{"Sass-style nesting with media/supports/container/layer bubbling; no custom bubble/unwrap or at-root options."}, Factory: func(map[string]any) (processor.Plugin, error) { return Plugin(), nil }}
}
func Plugin() processor.Plugin {
	return processor.Plugin{Name: Name, Visitor: processor.Visitor{OnceExit: func(root *ast.Root, res *result.Result) error { return flatten(root, res) }}}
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
		needsFlatten := false
		for _, child := range rule.Nodes {
			if _, ok := child.(*ast.Rule); ok {
				needsFlatten = true
			}
			if a, ok := child.(*ast.AtRule); ok && bubble(a.Name) {
				needsFlatten = true
			}
		}
		if !needsFlatten {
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
		changed := false
		for _, child := range append([]ast.Node(nil), rule.Nodes...) {
			if nested, ok := child.(*ast.Rule); ok {
				flush()
				selector, err := csssyntax.Nest(rule.Selector, nested.Selector)
				if err != nil {
					return err
				}
				nested.Selector = selector
				output = append(output, nested)
				changed = true
				continue
			}
			if at, ok := child.(*ast.AtRule); ok && bubble(at.Name) {
				flush()
				inner := ast.NewRule(rule.Selector)
				inner.SetSource(rule.Source())
				inner.Raws = ast.CloneRaws(rule.RawFormattingReadOnly())
				inner.Append(append([]ast.Node(nil), at.Nodes...)...)
				at.RemoveAll()
				at.Append(inner)
				output = append(output, at)
				changed = true
				continue
			}
			segment.Append(child)
		}
		flush()
		if !changed {
			rule.Append(segmentNodes(output)...)
			continue
		}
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
			if r, ok := n.(*ast.Rule); ok {
				has := false
				for _, c := range r.Nodes {
					if _, ok := c.(*ast.Rule); ok {
						has = true
					}
					if a, ok := c.(*ast.AtRule); ok && bubble(a.Name) {
						has = true
					}
				}
				if has {
					return flatten(container, res)
				}
			}
		}
	}
	return nil
}
func segmentNodes(nodes []ast.Node) []ast.Node {
	out := []ast.Node{}
	for _, n := range nodes {
		if r, ok := n.(*ast.Rule); ok {
			out = append(out, r.Nodes...)
		}
	}
	return out
}
func bubble(name string) bool {
	return name == "media" || name == "supports" || name == "container" || name == "layer" || name == "starting-style"
}
