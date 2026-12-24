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
	return pluginregistry.Descriptor{Name: Name, Version: "0.1.0", UpstreamPackage: "postcss-import", UpstreamVersion: "16.1.1", Modes: []string{"native", "staged", "compat"}, Synchronous: true, RequiresFilesystem: true, Defaults: map[string]any{}, Differences: []string{"Resolves local CSS and node_modules style, .css main, or index.css entries. Each file is included once per condition chain; identical content in different files is not deduplicated. Relative url() values are not rewritten and there are no JS resolver callbacks. External imports are hoisted; conditions that cannot be merged onto them are errors. Cycles report an error."}, Factory: func(map[string]any) (processor.Plugin, error) {
		if runtime.GOOS == "js" {
			return processor.Plugin{}, fmt.Errorf("filesystem import is unavailable in WASM")
		}
		return Plugin(), nil
	}}
}
func Plugin() processor.Plugin {
	return processor.Plugin{Name: Name, Visitor: processor.Visitor{Once: func(root *ast.Root, res *result.Result) error { return inline(root, res) }}}
}

// maxImports bounds expansion: distinct condition chains defeat deduplication.
const maxImports = 10000

type loader struct {
	res      *result.Result
	stack    map[string]bool
	seen     map[string]bool
	files    map[string]bool
	external map[ast.Node]bool
	charset  *ast.AtRule
	hoisted  *ast.AtRule
	count    int
	limit    int
}

func newLoader(res *result.Result) *loader {
	return &loader{res: res, stack: map[string]bool{}, seen: map[string]bool{}, files: map[string]bool{}, external: map[ast.Node]bool{}, limit: maxImports}
}

func inline(root *ast.Root, res *result.Result) error {
	l := newLoader(res)
	for _, node := range root.Children() {
		if at, ok := node.(*ast.AtRule); ok && strings.EqualFold(at.Name, "charset") {
			l.charset = at
			break
		}
	}
	if err := l.load(root, nil); err != nil {
		return err
	}
	hoistExternal(root, l.external)
	if l.hoisted != nil {
		root.Prepend(l.hoisted)
	}
	return nil
}

func isStatementLayer(at *ast.AtRule) bool {
	return strings.EqualFold(at.Name, "layer") && !at.HasBlock()
}

// load inlines the imports of one stylesheet. chain holds the raw conditions of
// every conditional import that led to it, outermost first.
func (l *loader) load(root ast.Container, chain []string) error {
	_, imported := root.(*ast.Root)
	imported = imported && len(l.stack) > 0
	// Imports are only valid before every other rule.
	preamble := true
	for _, node := range append([]ast.Node(nil), root.Children()...) {
		if err := l.res.CheckContext(); err != nil {
			return err
		}
		at, ok := node.(*ast.AtRule)
		if !ok {
			if _, comment := node.(*ast.Comment); !comment {
				preamble = false
			}
			continue
		}
		if strings.EqualFold(at.Name, "charset") {
			if err := l.addCharset(at, imported); err != nil {
				return err
			}
			continue
		}
		if !strings.EqualFold(at.Name, "import") {
			preamble = preamble && isStatementLayer(at)
			continue
		}
		if !preamble {
			l.res.Warn("@import must precede all other statements (besides @charset or @layer statements)", result.WarnOptions{Node: at})
			continue
		}
		if err := l.importRule(at, chain); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) addCharset(at *ast.AtRule, imported bool) error {
	if l.charset != nil && l.charset != at && !strings.EqualFold(l.charset.Params, at.Params) {
		return fmt.Errorf("incompatible @charset statements: %s and %s", l.charset.Params, at.Params)
	}
	if !imported {
		return nil
	}
	at.Remove()
	if l.charset == nil {
		l.charset, l.hoisted = at, at
	}
	return nil
}

func (l *loader) importRule(at *ast.AtRule, chain []string) error {
	target, condition, ok := parseTarget(at.Params)
	if !ok || strings.Contains(target, ":") || strings.HasPrefix(target, "//") || strings.HasPrefix(target, "#") {
		return l.keepExternal(at, condition, chain)
	}
	condition = strings.TrimSpace(condition)
	var groups [][2]string
	if condition != "" {
		var err error
		if groups, err = conditions(condition); err != nil {
			return err
		}
	}
	from := ""
	if src := at.Source(); src != nil && src.Input != nil {
		from = src.Input.File
	}
	filename, err := resolve(target, filepath.Dir(from))
	if err != nil {
		return err
	}
	if filename, err = filepath.Abs(filename); err != nil {
		return err
	}
	if filename, err = filepath.EvalSymlinks(filename); err != nil {
		return err
	}
	if l.stack[filename] {
		return fmt.Errorf("circular CSS import: %s", filename)
	}
	if condition != "" {
		chain = append(append([]string(nil), chain...), condition)
	}
	// Like postcss-import, include a file once per condition chain. Every
	// anonymous layer is distinct, so those chains are never deduplicated.
	key := filename + "\x00" + strings.Join(chain, "\x00")
	if l.seen[key] && !hasAnonymousLayer(chain) {
		at.Remove()
		return nil
	}
	l.seen[key] = true
	if l.count++; l.count > l.limit {
		return fmt.Errorf("CSS import expansion exceeds %d files", l.limit)
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	imported, err := processor.ParseInput(string(data), processor.Options{From: filename})
	if err != nil {
		return err
	}
	if !l.files[filename] {
		l.files[filename] = true
		l.res.Emit(result.Message{Type: "dependency", File: filename, Parent: from})
	}
	l.stack[filename] = true
	err = l.load(imported, chain)
	delete(l.stack, filename)
	if err != nil {
		return err
	}
	nodes := append([]ast.Node(nil), imported.Nodes...)
	if len(groups) > 0 {
		// Each imported source is a separate bundle, matching the upstream
		// treatment of transitive imports (including anonymous layers).
		wrapped := []ast.Node{}
		for start := 0; start < len(nodes); {
			// External imports cannot live inside a block.
			if l.external[nodes[start]] {
				wrapped = append(wrapped, nodes[start])
				start++
				continue
			}
			end := start + 1
			for end < len(nodes) && !l.external[nodes[end]] && sameInput(nodes[start], nodes[end]) {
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
	return at.ReplaceWith(nodes...)
}

// keepExternal leaves an import for the browser, moving inherited conditions
// onto it. Combinations that CSS cannot express on one rule are rejected.
func (l *loader) keepExternal(at *ast.AtRule, own string, chain []string) error {
	l.external[at] = true
	if len(chain) == 0 {
		return nil
	}
	if len(chain) > 1 || strings.TrimSpace(own) != "" || hasAnonymousLayer(chain) {
		return fmt.Errorf("cannot combine import conditions for external @import %s", at.Params)
	}
	at.Params += " " + chain[0]
	return nil
}

func hasAnonymousLayer(chain []string) bool {
	for _, condition := range chain {
		groups, err := conditions(condition)
		if err != nil {
			continue
		}
		for _, group := range groups {
			if group[0] == "layer" && strings.TrimSpace(group[1]) == "" {
				return true
			}
		}
	}
	return false
}

// hoistExternal moves external imports that ended up after inlined rules back
// into the leading part of the stylesheet, where browsers honor them.
func hoistExternal(root *ast.Root, external map[ast.Node]bool) {
	var first ast.Node
	var late []ast.Node
	for _, node := range root.Children() {
		if first != nil {
			if external[node] {
				late = append(late, node)
			}
			continue
		}
		switch n := node.(type) {
		case *ast.Comment:
		case *ast.AtRule:
			if !strings.EqualFold(n.Name, "import") && !strings.EqualFold(n.Name, "charset") && !isStatementLayer(n) {
				first = node
			}
		default:
			first = node
		}
	}
	for _, node := range late {
		node.Remove()
		root.InsertBefore(first, node)
	}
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

const cssSpace = " \t\n\r\f"

// trimCondition drops the whitespace and comments that separate conditions.
func trimCondition(s string) string {
	for {
		s = strings.Trim(s, cssSpace)
		if !strings.HasPrefix(s, "/*") {
			return s
		}
		end := strings.Index(s[2:], "*/")
		if end < 0 {
			return s
		}
		s = s[end+4:]
	}
}

// cutKeyword matches a condition keyword ASCII case-insensitively and reports
// what follows it.
func cutKeyword(s, keyword string) (string, bool) {
	if len(s) < len(keyword) || !strings.EqualFold(s[:len(keyword)], keyword) {
		return "", false
	}
	rest := s[len(keyword):]
	if rest == "" || rest[0] == '(' || strings.IndexByte(cssSpace, rest[0]) >= 0 || strings.HasPrefix(rest, "/*") {
		return rest, true
	}
	return "", false
}

func conditions(input string) ([][2]string, error) {
	rest := trimCondition(input)
	out := [][2]string{}
	for _, kind := range []string{"layer", "supports"} {
		after, ok := cutKeyword(rest, kind)
		if !ok {
			continue
		}
		if !strings.HasPrefix(after, "(") {
			if kind == "layer" {
				out = append(out, [2]string{"layer", ""})
				rest = trimCondition(after)
			}
			continue
		}
		tokens, err := csssyntax.Parse(after)
		if err != nil {
			return nil, err
		}
		if len(tokens) == 0 || tokens[0].Kind != "group" {
			return nil, fmt.Errorf("invalid import condition")
		}
		group := tokens[0]
		value := group.Text[1 : len(group.Text)-1]
		if kind == "supports" && !isSupportsCondition(value) {
			value = "(" + value + ")"
		}
		out = append(out, [2]string{kind, value})
		rest = trimCondition(after[group.End:])
	}
	if rest != "" {
		out = append(out, [2]string{"media", rest})
	}
	return out, nil
}

func isSupportsCondition(value string) bool {
	value = trimCondition(value)
	if strings.HasPrefix(value, "(") {
		return true
	}
	if _, ok := cutKeyword(value, "not"); ok {
		return true
	}
	after, ok := cutKeyword(value, "selector")
	return ok && strings.HasPrefix(after, "(")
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
			// "main" usually names a JavaScript entry; accept it only for CSS.
			if !strings.EqualFold(filepath.Ext(pkg.Main), ".css") {
				pkg.Main = ""
			}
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
