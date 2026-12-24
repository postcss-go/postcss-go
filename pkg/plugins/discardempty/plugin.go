// Package discardempty removes empty rules, declarations, and at-rules.
// Behavior follows postcss-discard-empty 9.0.3, except removal messages,
// which wait for the shared message stream.
package discardempty

import (
	"strings"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

const (
	// Name is the namespaced native plugin id.
	Name = "@postcss-go/discard-empty"
	// Version is this implementation, not the upstream package version.
	Version = "0.1.0"
	// UpstreamPackage is the PostCSS plugin this subset tracks.
	UpstreamPackage = "postcss-discard-empty"
	// UpstreamVersion is the cssnano source this behavior was checked against.
	UpstreamVersion = "9.0.3"
)

// Descriptor registers the plugin.
func Descriptor() pluginregistry.Descriptor {
	return pluginregistry.Descriptor{
		Name:            Name,
		Version:         Version,
		UpstreamPackage: UpstreamPackage,
		UpstreamVersion: UpstreamVersion,
		Differences: []string{
			"Does not emit upstream type:removal messages.",
			"Accepts no options.",
		},
		Defaults:    map[string]any{},
		Modes:       []string{"native", "staged", "compat"},
		Synchronous: true,
		Factory: func(map[string]any) (processor.Plugin, error) {
			return Plugin(), nil
		},
	}
}

// Plugin returns the legacy native plugin.
func Plugin() processor.Plugin {
	return processor.Plugin{
		Name: Name,
		Visitor: processor.Visitor{
			OnceExit: func(root *ast.Root, _ *result.Result) error {
				nonEmpty := map[string]struct{}{}
				children := append([]ast.Node(nil), root.Nodes...)
				for _, child := range children {
					discardEmpty(child, nil, nonEmpty)
				}
				return nil
			},
		},
	}
}

func discardEmpty(node ast.Node, layerPath []string, nonEmpty map[string]struct{}) {
	sub, hasSub := subtree(node)
	isLayer, layerName := layerInfo(node)
	current := layerPath
	if layerName != "" {
		current = append(append([]string{}, layerPath...), layerPathParts(layerName)...)
	}
	if hasSub {
		children := append([]ast.Node(nil), sub...)
		for _, child := range children {
			if child.Parent() == nil {
				continue
			}
			discardEmpty(child, current, nonEmpty)
		}
		sub, hasSub = subtree(node)
	}

	isEmptyLayer := isLayer && layerName != "" && hasSub && len(sub) == 0
	layerKey := strings.Join(current, "\x00")
	if shouldDiscard(node, sub, hasSub, isLayer, isEmptyLayer, layerKey, nonEmpty) {
		node.Remove()
		return
	}
	if isLayer && hasSub && len(sub) > 0 {
		nonEmpty[layerKey] = struct{}{}
	}
}

func shouldDiscard(node ast.Node, sub []ast.Node, hasSub, isLayer, isEmptyLayer bool, layerKey string, nonEmpty map[string]struct{}) bool {
	switch current := node.(type) {
	case *ast.Declaration:
		return current.Value == "" && !strings.HasPrefix(current.Prop, "--")
	case *ast.Rule:
		if current.Selector == "" {
			return true
		}
		return hasSub && len(sub) == 0 && !isLayer
	case *ast.AtRule:
		if hasSub && len(sub) == 0 && !isLayer {
			return true
		}
		if isEmptyLayer {
			_, seen := nonEmpty[layerKey]
			if seen {
				return true
			}
		}
		if !hasSub && current.Params == "" {
			return true
		}
		if current.Params == "" && (!hasSub || len(sub) == 0) {
			return true
		}
		return false
	default:
		return hasSub && len(sub) == 0 && !isLayer
	}
}

func subtree(node ast.Node) ([]ast.Node, bool) {
	switch current := node.(type) {
	case *ast.Rule:
		return current.Nodes, true
	case *ast.Root:
		return current.Nodes, true
	case *ast.AtRule:
		if !current.Block {
			return nil, false
		}
		if current.Nodes == nil {
			return []ast.Node{}, true
		}
		return current.Nodes, true
	default:
		return nil, false
	}
}

func layerInfo(node ast.Node) (bool, string) {
	atRule, ok := node.(*ast.AtRule)
	if !ok || atRule.Name != "layer" {
		return false, ""
	}
	return true, strings.TrimSpace(atRule.Params)
}

func layerPathParts(layerName string) []string {
	var path []string
	var component strings.Builder
	escaped := false
	for _, character := range layerName {
		if character == '\\' && !escaped {
			escaped = true
			component.WriteRune(character)
			continue
		}
		if character == '.' && !escaped {
			path = append(path, strings.TrimSpace(component.String()))
			component.Reset()
			escaped = false
			continue
		}
		component.WriteRune(character)
		escaped = false
	}
	path = append(path, strings.TrimSpace(component.String()))
	return path
}
