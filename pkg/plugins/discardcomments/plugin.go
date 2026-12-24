// Package discardcomments removes CSS comments while keeping important
// comments by default. It is a subset of postcss-discard-comments 9.0.3:
// comment text is scanned directly, without postcss-selector-parser.
package discardcomments

import (
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

const (
	// Name is the namespaced native plugin id.
	Name = "@postcss-go/discard-comments"
	// Version is this implementation, not the upstream package version.
	Version = "0.1.0"
	// UpstreamPackage is the PostCSS plugin this subset tracks.
	UpstreamPackage = "postcss-discard-comments"
	// UpstreamVersion is the cssnano source this behavior was checked against.
	UpstreamVersion = "9.0.3"
)

// Options configures comment removal. RemoveFunction is not accepted: native
// execution only allows JSON values, and remove:true is rejected.
type Options struct {
	RemoveAll         bool
	RemoveAllButFirst bool
	// RemoveFalse keeps the upstream remove:false path, which still applies
	// the default important-comment policy because a non-function value is
	// ignored by the upstream check.
	RemoveFalse bool
}

// Descriptor registers the plugin and its option schema.
func Descriptor() pluginregistry.Descriptor {
	return pluginregistry.Descriptor{
		Name:            Name,
		Version:         Version,
		UpstreamPackage: UpstreamPackage,
		UpstreamVersion: UpstreamVersion,
		Differences: []string{
			"Does not accept a remove function.",
			"Scans comment text directly and does not use postcss-selector-parser.",
			"Does not normalize comment-free strings with list.space.",
			"Does not claim drop-in compatibility with the postcss-discard-comments package name.",
		},
		Defaults: map[string]any{
			"removeAll":         false,
			"removeAllButFirst": false,
		},
		Modes:       []string{"native", "staged", "compat"},
		Synchronous: true,
		Options: []pluginregistry.OptionField{
			{Name: "removeAll", Kind: pluginregistry.OptionBool},
			{Name: "removeAllButFirst", Kind: pluginregistry.OptionBool},
			{Name: "remove", Kind: pluginregistry.OptionBool, AllowFalse: true},
		},
		Factory: func(options map[string]any) (processor.Plugin, error) {
			return Plugin(optionsFromMap(options)), nil
		},
	}
}

// Plugin returns the legacy native plugin for the given options.
func Plugin(options Options) processor.Plugin {
	return processor.Plugin{
		Name: Name,
		Prepare: func(*result.Result) processor.Visitor {
			remover := newRemover(options)
			return processor.Visitor{
				OnceExit: func(root *ast.Root, _ *result.Result) error {
					return ast.Walk(root, func(node ast.Node) error {
						processNode(node, remover)
						return nil
					})
				},
			}
		},
	}
}

func optionsFromMap(options map[string]any) Options {
	parsed := Options{}
	if value, ok := options["removeAll"].(bool); ok {
		parsed.RemoveAll = value
	}
	if value, ok := options["removeAllButFirst"].(bool); ok {
		parsed.RemoveAllButFirst = value
	}
	if value, ok := options["remove"].(bool); ok && !value {
		parsed.RemoveFalse = true
	}
	return parsed
}

type remover struct {
	options  Options
	hasFirst bool
}

func newRemover(options Options) *remover {
	return &remover{options: options}
}

func (r *remover) canRemove(comment string) bool {
	if stringsHasBangPrefix(comment) {
		if r.options.RemoveAll || r.hasFirst {
			return true
		}
		if r.options.RemoveAllButFirst && !r.hasFirst {
			r.hasFirst = true
			return false
		}
		return false
	}
	return true
}

func stringsHasBangPrefix(comment string) bool {
	return len(comment) > 0 && comment[0] == '!'
}

func processNode(node ast.Node, remover *remover) {
	if comment, ok := node.(*ast.Comment); ok {
		if remover.canRemove(comment.Text) {
			comment.Remove()
		}
		return
	}
	if between, ok := ast.LookupRawString(node, "between"); ok {
		ast.SetRawString(node, "between", replaceComments(between, remover, " "))
	}
	switch current := node.(type) {
	case *ast.Declaration:
		processDeclaration(current, remover)
	case *ast.Rule:
		processRule(current, remover)
	case *ast.AtRule:
		processAtRule(current, remover)
	}
}

func processDeclaration(node *ast.Declaration, remover *remover) {
	source := node.Value
	if raw, ok := ast.LookupRaw(node, "value"); ok {
		if value, ok := raw.(ast.RawValue); ok && value.Raw != "" {
			if value.Value == node.Value {
				source = value.Raw
			}
			ast.DeleteRaw(node, "value")
		}
	}
	// Scan each comment once: removeAllButFirst carries state across the tree.
	node.Value = replaceComments(source, remover, " ")
	if important, ok := ast.LookupRawString(node, "important"); ok {
		replaced := replaceComments(important, remover, " ")
		if commentRemains(replaced) {
			ast.SetRawString(node, "important", replaced)
		} else {
			ast.SetRawString(node, "important", "!important")
		}
	}
}

func processRule(node *ast.Rule, remover *remover) {
	if raw, ok := ast.LookupRaw(node, "selector"); ok {
		if value, ok := raw.(ast.RawValue); ok && value.Raw != "" {
			value.Raw = replaceComments(value.Raw, remover, "")
			ast.SetRawValue(node, "selector", value)
			return
		}
	}
	if stringsContainsComment(node.Selector) {
		node.Selector = replaceComments(node.Selector, remover, "")
	}
}

func processAtRule(node *ast.AtRule, remover *remover) {
	if afterName, ok := ast.LookupRawString(node, "afterName"); ok && stringsContainsComment(afterName) {
		replaced := replaceComments(afterName, remover, " ")
		if replaced == "" {
			ast.SetRawString(node, "afterName", " ")
		} else {
			ast.SetRawString(node, "afterName", " "+replaced+" ")
		}
	}
	if raw, ok := ast.LookupRaw(node, "params"); ok {
		if value, ok := raw.(ast.RawValue); ok && value.Raw != "" {
			value.Raw = replaceComments(value.Raw, remover, " ")
			ast.SetRawValue(node, "params", value)
			return
		}
	}
	if stringsContainsComment(node.Params) {
		node.Params = replaceComments(node.Params, remover, " ")
	}
}

func stringsContainsComment(value string) bool {
	return len(value) > 0 && containsCommentMarker(value)
}

func containsCommentMarker(value string) bool {
	for index := 0; index+1 < len(value); index++ {
		if value[index] == '/' && value[index+1] == '*' {
			return true
		}
	}
	return false
}
