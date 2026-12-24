package api

import "fmt"
import "github.com/postcss-go/postcss-go/internal/ast"

// NodeView exposes tracked edits without handing plugins a writable AST pointer.
// Use View at the legacy API boundary; new callbacks should retain views only.
type NodeView struct{ node Node }

func View(node Node) NodeView               { return NodeView{node: node} }
func (v NodeView) Type() NodeType           { return v.node.Type() }
func (v NodeView) Parent() (NodeView, bool) { p := v.node.Parent(); return NodeView{node: p}, p != nil }
func (v NodeView) Children() []NodeView {
	c, ok := v.node.(Container)
	if !ok {
		return nil
	}
	out := make([]NodeView, len(c.Children()))
	for i, n := range c.Children() {
		out[i] = View(n)
	}
	return out
}
func (v NodeView) Remove() {
	parent := v.node.Parent()
	v.node.Remove()
	if parent != nil {
		ast.MarkDirty(parent)
	}
}
func (v NodeView) Clone() NodeView { return View(v.node.Clone()) }
func (v NodeView) Append(children ...NodeView) error {
	c, ok := v.node.(Container)
	if !ok {
		return fmt.Errorf("node is not a container")
	}
	for _, child := range children {
		for ancestor := v.node; ancestor != nil; ancestor = ancestor.Parent() {
			if ancestor == child.node {
				return fmt.Errorf("cannot create an AST cycle")
			}
		}
	}
	for _, child := range children {
		previous := child.node.Parent()
		c.Append(child.node)
		if previous != nil {
			ast.MarkDirty(previous)
		}
		// As in PostCSS, an inserted subtree is visited again at its new position.
		_ = ast.Walk(child.node, func(node ast.Node) error { ast.MarkDirty(node); return nil })
	}
	ast.MarkDirty(v.node)
	return nil
}
func (v NodeView) Field(name string) (string, error) {
	field, err := v.field(name)
	if err != nil {
		return "", err
	}
	return *field, nil
}
func (v NodeView) Set(name, value string) error {
	field, err := v.field(name)
	if err != nil {
		return err
	}
	if *field != value {
		*field = value
		ast.MarkDirty(v.node)
	}
	return nil
}
func (v NodeView) field(name string) (*string, error) {
	switch n := v.node.(type) {
	case *Declaration:
		if name == "prop" {
			return &n.Prop, nil
		}
		if name == "value" {
			return &n.Value, nil
		}
	case *Rule:
		if name == "selector" {
			return &n.Selector, nil
		}
	case *AtRule:
		if name == "name" {
			return &n.Name, nil
		}
		if name == "params" {
			return &n.Params, nil
		}
	case *Comment:
		if name == "text" {
			return &n.Text, nil
		}
	}
	return nil, fmt.Errorf("unsupported field %q on %s", name, v.node.Type())
}

// PluginContext exposes result operations without exposing writable AST structs.
type PluginContext struct{ result *Result }

func (c *PluginContext) Root() NodeView      { return View(c.result.Root) }
func (c *PluginContext) Emit(m Message)      { c.result.Emit(m) }
func (c *PluginContext) Warn(text string)    { c.result.Warn(text) }
func (c *PluginContext) CheckContext() error { return c.result.CheckContext() }

type TrackedListener func(NodeView, *PluginContext) error
type TrackedVisitor struct {
	AtRuleNamed, AtRuleExitNamed, DeclarationProp, DeclarationExitProp                                                     map[string]TrackedListener
	Once, OnceExit, Root, RootExit, Rule, RuleExit, AtRule, AtRuleExit, Declaration, DeclarationExit, Comment, CommentExit TrackedListener
}

// TrackedPlugin opts into mutation-driven revisits. Prepare runs once per input.
func TrackedPlugin(name string, prepare func(*PluginContext) TrackedVisitor) Plugin {
	return Plugin{Name: name, Tracked: true, Prepare: func(result *Result) Visitor {
		ctx := &PluginContext{result: result}
		v := prepare(ctx)
		out := Visitor{}
		if v.Once != nil {
			out.Once = func(node *Root, _ *Result) error { return v.Once(View(node), ctx) }
		}
		if v.OnceExit != nil {
			out.OnceExit = func(node *Root, _ *Result) error { return v.OnceExit(View(node), ctx) }
		}
		if v.Root != nil {
			out.Root = func(node *Root, _ *Result) error { return v.Root(View(node), ctx) }
		}
		if v.RootExit != nil {
			out.RootExit = func(node *Root, _ *Result) error { return v.RootExit(View(node), ctx) }
		}
		if v.Rule != nil {
			out.Rule = func(node *Rule, _ *Result) error { return v.Rule(View(node), ctx) }
		}
		if v.RuleExit != nil {
			out.RuleExit = func(node *Rule, _ *Result) error { return v.RuleExit(View(node), ctx) }
		}
		if v.AtRule != nil {
			out.AtRule = func(node *AtRule, _ *Result) error { return v.AtRule(View(node), ctx) }
		}
		if v.AtRuleExit != nil {
			out.AtRuleExit = func(node *AtRule, _ *Result) error { return v.AtRuleExit(View(node), ctx) }
		}
		if v.Declaration != nil {
			out.Declaration = func(node *Declaration, _ *Result) error { return v.Declaration(View(node), ctx) }
		}
		if v.DeclarationExit != nil {
			out.DeclarationExit = func(node *Declaration, _ *Result) error { return v.DeclarationExit(View(node), ctx) }
		}
		if v.Comment != nil {
			out.Comment = func(node *Comment, _ *Result) error { return v.Comment(View(node), ctx) }
		}
		if v.CommentExit != nil {
			out.CommentExit = func(node *Comment, _ *Result) error { return v.CommentExit(View(node), ctx) }
		}
		if v.AtRuleNamed != nil {
			out.AtRuleNamed = map[string]func(*AtRule, *Result) error{}
			for key, listener := range v.AtRuleNamed {
				if listener != nil {
					out.AtRuleNamed[key] = func(node *AtRule, _ *Result) error { return listener(View(node), ctx) }
				}
			}
		}
		if v.AtRuleExitNamed != nil {
			out.AtRuleExitNamed = map[string]func(*AtRule, *Result) error{}
			for key, listener := range v.AtRuleExitNamed {
				if listener != nil {
					out.AtRuleExitNamed[key] = func(node *AtRule, _ *Result) error { return listener(View(node), ctx) }
				}
			}
		}
		if v.DeclarationProp != nil {
			out.DeclarationProp = map[string]func(*Declaration, *Result) error{}
			for key, listener := range v.DeclarationProp {
				if listener != nil {
					out.DeclarationProp[key] = func(node *Declaration, _ *Result) error { return listener(View(node), ctx) }
				}
			}
		}
		if v.DeclarationExitProp != nil {
			out.DeclarationExitProp = map[string]func(*Declaration, *Result) error{}
			for key, listener := range v.DeclarationExitProp {
				if listener != nil {
					out.DeclarationExitProp[key] = func(node *Declaration, _ *Result) error { return listener(View(node), ctx) }
				}
			}
		}
		return out
	}}
}
