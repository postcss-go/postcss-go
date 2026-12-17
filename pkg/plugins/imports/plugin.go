// Package imports resolves local CSS imports in a native filesystem host.
package imports

import (
	"encoding/json"
	"fmt"
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/pkg/csssyntax"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const Name = "@postcss-go/import"

func Descriptor() pluginregistry.Descriptor {
	return pluginregistry.Descriptor{Name: Name, Version: "0.1.0", UpstreamPackage: "postcss-import", UpstreamVersion: "16.1.1", Modes: []string{"native", "staged", "compat"}, Synchronous: true, RequiresFilesystem: true, Defaults: map[string]any{}, Differences: []string{"Resolves local CSS and node_modules style/main/index.css entries. No content deduplication or JS resolver callbacks. Cycles report an error."}, Factory: func(map[string]any) (processor.Plugin, error) {
		if runtime.GOOS == "js" {
			return processor.Plugin{}, fmt.Errorf("filesystem import is unavailable in WASM")
		}
		return Plugin(), nil
	}}
}
func Plugin() processor.Plugin {
	return processor.Plugin{Name: Name, Visitor: processor.Visitor{Once: func(root *ast.Root, res *result.Result) error { return load(root, res, map[string]bool{}) }}}
}
func load(root ast.Container, res *result.Result, stack map[string]bool) error {
	for _, node := range append([]ast.Node(nil), root.Children()...) {
		if err := res.CheckContext(); err != nil {
			return err
		}
		at, ok := node.(*ast.AtRule)
		if !ok || at.Name != "import" {
			continue
		}
		target, condition, ok := parseTarget(at.Params)
		if !ok {
			continue
		}
		if strings.Contains(target, ":") || strings.HasPrefix(target, "//") || strings.HasPrefix(target, "#") {
			continue
		}
		from := ""
		if src := at.Source(); src != nil && src.Input != nil {
			from = src.Input.File
		}
		filename, resolveErr := resolve(target, filepath.Dir(from))
		if resolveErr != nil {
			return resolveErr
		}
		filename, err := filepath.Abs(filename)
		if err != nil {
			return err
		}
		filename, err = filepath.EvalSymlinks(filename)
		if err != nil {
			return err
		}
		if stack[filename] {
			return fmt.Errorf("circular CSS import: %s", filename)
		}
		data, err := os.ReadFile(filename)
		if err != nil {
			return err
		}
		imported, err := processor.ParseInput(string(data), processor.Options{From: filename})
		if err != nil {
			return err
		}
		res.Emit(result.Message{Type: "dependency", File: filename, Parent: from})
		stack[filename] = true
		err = load(imported, res, stack)
		delete(stack, filename)
		if err != nil {
			return err
		}
		nodes := append([]ast.Node(nil), imported.Nodes...)
		if strings.TrimSpace(condition) != "" {
			groups, err := conditions(condition)
			if err != nil {
				return err
			}
			// Each imported source is a separate bundle, matching the upstream
			// treatment of transitive imports (including anonymous layers).
			wrapped := []ast.Node{}
			for start := 0; start < len(nodes); {
				end := start + 1
				for end < len(nodes) && sameInput(nodes[start], nodes[end]) {
					end++
				}
				bundle := nodes[start:end]
				// Conditions are parsed layer/supports/media; construct inner
				// layer first so media is the outermost condition.
				for i := 0; i < len(groups); i++ {
					wrapper := ast.NewAtRule(groups[i][0], groups[i][1])
					wrapper.Block = true
					wrapper.SetSource(at.Source())
					wrapper.Append(bundle...)
					bundle = []ast.Node{wrapper}
				}
				wrapped = append(wrapped, bundle...)
				start = end
			}
			nodes = wrapped
		}
		if err := at.ReplaceWith(nodes...); err != nil {
			return err
		}
	}
	return nil
}
func parseTarget(params string) (string, string, bool) {
	s := strings.TrimSpace(params)
	isURL := strings.HasPrefix(strings.ToLower(s), "url(")
	if isURL {
		s = strings.TrimSpace(s[4:])
	}
	if len(s) == 0 {
		return "", "", false
	}
	end := 0
	target := ""
	if s[0] == '\'' || s[0] == '"' {
		quote := s[0]
		end = 1
		for end < len(s) && s[end] != quote {
			if s[end] == '\\' {
				return "", "", false
			}
			end++
		}
		if end >= len(s) {
			return "", "", false
		}
		target = s[1:end]
		end++
	} else if isURL {
		end = strings.IndexByte(s, ')')
		if end < 0 {
			return "", "", false
		}
		target = strings.TrimSpace(s[:end])
	} else {
		return "", "", false
	}
	rest := strings.TrimSpace(s[end:])
	if isURL {
		if !strings.HasPrefix(rest, ")") {
			return "", "", false
		}
		rest = strings.TrimSpace(rest[1:])
	}

	return target, rest, true
}

func conditions(input string) ([][2]string, error) {
	rest := strings.TrimSpace(input)
	out := [][2]string{}
	for _, kind := range []string{"layer", "supports"} {
		if kind == "layer" && (rest == "layer" || strings.HasPrefix(rest, "layer ")) {
			out = append(out, [2]string{"layer", ""})
			rest = strings.TrimSpace(rest[5:])
			continue
		}
		if strings.HasPrefix(rest, kind+"(") {
			tokens, err := csssyntax.Parse(rest[len(kind):])
			if err != nil {
				return nil, err
			}
			if len(tokens) == 0 || tokens[0].Kind != "group" {
				return nil, fmt.Errorf("invalid import condition")
			}
			group := tokens[0]
			value := group.Text[1 : len(group.Text)-1]
			if kind == "supports" && !strings.HasPrefix(value, "(") && !strings.HasPrefix(value, "not ") && !strings.HasPrefix(value, "selector(") {
				value = "(" + value + ")"
			}
			out = append(out, [2]string{kind, value})
			rest = strings.TrimSpace(rest[len(kind)+group.End:])
		}
	}
	if rest != "" {
		out = append(out, [2]string{"media", rest})
	}
	return out, nil
}
func resolve(target, dir string) (string, error) {
	candidate := target
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(dir, target)
	}
	if found := resolveFile(candidate); found != "" {
		return found, nil
	}
	if !strings.HasPrefix(target, ".") && !filepath.IsAbs(target) {
		for current := dir; ; current = filepath.Dir(current) {
			if found := resolveFile(filepath.Join(current, "node_modules", target)); found != "" {
				return found, nil
			}
			if filepath.Dir(current) == current {
				break
			}
		}
	}
	return "", fmt.Errorf("cannot resolve CSS import %q from %s", target, dir)
}
func resolveFile(name string) string {
	for _, candidate := range []string{name, name + ".css"} {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	if data, err := os.ReadFile(filepath.Join(name, "package.json")); err == nil {
		var pkg struct {
			Style string `json:"style"`
			Main  string `json:"main"`
		}
		if json.Unmarshal(data, &pkg) == nil {
			for _, entry := range []string{pkg.Style, pkg.Main} {
				if entry != "" {
					candidate := filepath.Join(name, entry)
					if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
						return candidate
					}
				}
			}
		}
	}
	candidate := filepath.Join(name, "index.css")
	if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
		return candidate
	}
	return ""
}

func sameInput(a, b ast.Node) bool {
	return a.Source() != nil && b.Source() != nil && a.Source().Input == b.Source().Input
}
