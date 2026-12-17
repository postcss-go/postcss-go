package processor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/parser"
	"github.com/postcss-go/postcss-go/internal/result"
	"github.com/postcss-go/postcss-go/internal/sourcemap"
	"github.com/postcss-go/postcss-go/internal/stringifier"
	"github.com/postcss-go/postcss-go/internal/utils"
)

type Options struct {
	Context             context.Context `json:"-"`
	From                string          `json:"from,omitempty"`
	To                  string          `json:"to,omitempty"`
	Map                 bool            `json:"map,omitempty"`
	MapAuto             bool            `json:"mapAuto,omitempty"`
	MapFile             string          `json:"mapFile,omitempty"`
	PreviousMap         string          `json:"previousMap,omitempty"`
	PreviousMapPath     string          `json:"previousMapPath,omitempty"`
	PreviousMapURL      string          `json:"previousMapUrl,omitempty"`
	PreviousMapDisabled bool            `json:"previousMapDisabled,omitempty"`
	SourceMapFrom       string          `json:"sourceMapFrom,omitempty"`
	SourcesContent      *bool           `json:"sourcesContent,omitempty"`
	Absolute            bool            `json:"absolute,omitempty"`
	PreserveAnnotation  bool            `json:"preserveAnnotation,omitempty"`
	// MapInline is a pointer so JSON/bridge callers can distinguish unset (nil)
	// from explicit false. Bare Map:true with no output-mode flags defaults to inline.
	MapInline             *bool  `json:"mapInline,omitempty"`
	MapInlineAuto         bool   `json:"mapInlineAuto,omitempty"`
	MapAnnotation         string `json:"mapAnnotation,omitempty"`
	MapAnnotationDefault  bool   `json:"mapAnnotationDefault,omitempty"`
	MapAnnotationDisabled bool   `json:"mapAnnotationDisabled,omitempty"`
}

var sourceMapAnnotationPattern = regexp.MustCompile(`(?s)/\*\s*# sourceMappingURL=(.*?)\*/`)

const maxPreviousMapBytes = 32 << 20

type Visitor struct {
	Once                func(*ast.Root, *result.Result) error
	OnceExit            func(*ast.Root, *result.Result) error
	Document            func(*ast.Document, *result.Result) error
	DocumentExit        func(*ast.Document, *result.Result) error
	Root                func(*ast.Root, *result.Result) error
	RootExit            func(*ast.Root, *result.Result) error
	Rule                func(*ast.Rule, *result.Result) error
	RuleExit            func(*ast.Rule, *result.Result) error
	AtRule              func(*ast.AtRule, *result.Result) error
	AtRuleNamed         map[string]func(*ast.AtRule, *result.Result) error
	AtRuleExit          func(*ast.AtRule, *result.Result) error
	AtRuleExitNamed     map[string]func(*ast.AtRule, *result.Result) error
	Declaration         func(*ast.Declaration, *result.Result) error
	DeclarationProp     map[string]func(*ast.Declaration, *result.Result) error
	DeclarationExit     func(*ast.Declaration, *result.Result) error
	DeclarationExitProp map[string]func(*ast.Declaration, *result.Result) error
	Comment             func(*ast.Comment, *result.Result) error
	CommentExit         func(*ast.Comment, *result.Result) error
}

type Plugin struct {
	Tracked bool // Opt in to mutation-driven revisits. Legacy direct-field plugins retain single traversal.
	Name    string
	Prepare func(*result.Result) Visitor
	Visitor
}

type Processor struct {
	plugins []Plugin
}

func New(plugins ...Plugin) *Processor {
	return &Processor{plugins: append([]Plugin(nil), plugins...)}
}

func (p *Processor) Use(plugin Plugin) *Processor {
	p.plugins = append(p.plugins, plugin)
	return p
}

func (p *Processor) Process(css string, optsList ...Options) (*result.Result, error) {
	var opts Options
	if len(optsList) > 0 {
		opts = optsList[0]
	}
	applyBareMapDefaults(&opts)
	var previousMap, previousMapURL string
	if opts.Map || opts.MapAuto {
		var err error
		previousMap, previousMapURL, err = previousSourceMap(css, opts)
		if err != nil {
			return nil, err
		}
	}
	mapEnabled := opts.Map || (opts.MapAuto && previousMap != "")
	resolveMapOutputMode(&opts, css, previousMap)
	root, err := parser.Parse(css, sourcemap.Options{
		From:         opts.From,
		SourceMap:    []byte(previousMap),
		SourceMapURL: previousMapURL,
		TrackSource:  mapEnabled,
	})
	if err != nil {
		return nil, err
	}
	return p.finish(root, opts, mapEnabled)
}

// ProcessRoot runs the plugin lifecycle and stringifier on an existing root.
// It does not parse CSS again and does not drop input, source, or raws already
// stored on the tree.
func (p *Processor) ProcessRoot(root *ast.Root, optsList ...Options) (*result.Result, error) {
	if root == nil {
		return nil, fmt.Errorf("process root is nil")
	}
	var opts Options
	if len(optsList) > 0 {
		opts = optsList[0]
	}
	applyBareMapDefaults(&opts)
	var css string
	hasPreviousMap := false
	if source := root.Source(); source != nil && source.Input != nil {
		css = source.Input.CSS
		hasPreviousMap = source.Input.HasSourceMap()
	}
	// Existing nodes already own their input mappings. MapAuto only enables
	// output when there is a previous map, just as it does for Process(css).
	mapEnabled := opts.Map || (opts.MapAuto && hasPreviousMap)
	previous := ""
	if hasPreviousMap {
		previous = "present"
	}
	resolveMapOutputMode(&opts, css, previous)
	return p.finish(root, opts, mapEnabled)
}

func (p *Processor) finish(root *ast.Root, opts Options, mapEnabled bool) (*result.Result, error) {
	res := &result.Result{Root: root}
	res.Context = opts.Context
	if err := res.CheckContext(); err != nil {
		return nil, err
	}

	visitors := make([]Plugin, 0, len(p.plugins))
	for _, plugin := range p.plugins {
		active := plugin
		if err := res.CheckContext(); err != nil {
			return nil, err
		}
		res.LastPlugin = plugin.Name
		if plugin.Prepare != nil {
			active.Visitor = mergeVisitors(plugin.Visitor, plugin.Prepare(res))
		}
		visitors = append(visitors, active)
	}

	for _, plugin := range visitors {
		if err := res.CheckContext(); err != nil {
			return nil, err
		}
		res.LastPlugin = plugin.Name
		if plugin.Once != nil {
			if err := plugin.Once(root, res); err != nil {
				return nil, err
			}
		}
	}

	// Every new processor invocation starts with a fresh traversal.
	_ = ast.Walk(root, func(n ast.Node) error { ast.MarkDirty(n); return nil })
	tracked := false
	for _, p := range visitors {
		tracked = tracked || p.Tracked
	}
	for !root.IsClean() {
		if err := res.CheckContext(); err != nil {
			return nil, err
		}
		visit := walk
		if tracked {
			visit = walkTracked
		}
		if err := visit(root, res, visitors); err != nil {
			return nil, err
		}
		if !tracked {
			break
		}
	}

	for _, plugin := range visitors {
		if err := res.CheckContext(); err != nil {
			return nil, err
		}
		res.LastPlugin = plugin.Name
		if plugin.OnceExit != nil {
			if err := plugin.OnceExit(root, res); err != nil {
				return nil, err
			}
		}
	}

	if mapEnabled {
		stringified, err := stringifier.StringifyWithSourceMap(root, stringifier.SourceMapOptions{
			From:               opts.From,
			To:                 opts.To,
			MapFile:            opts.MapFile,
			SourceMapFrom:      opts.SourceMapFrom,
			SourcesContent:     opts.SourcesContent,
			Absolute:           opts.Absolute,
			PreserveAnnotation: opts.PreserveAnnotation,
		})
		if err != nil {
			return nil, err
		}
		res.CSS = stringified.CSS
		res.Map = stringified.Map
		applyMapAnnotation(res, opts)
		setResultMapFile(res, opts)
		return res, nil
	}

	if opts.PreserveAnnotation {
		res.CSS = stringifier.Stringify(root)
	} else {
		res.CSS = stringifier.StringifyWithoutSourceMapAnnotations(root)
	}
	return res, nil
}

// NoWork processes source-map behavior for an empty plugin pipeline without
// parsing or re-stringifying CSS.
func NoWork(css string, opts Options) (*result.Result, error) {
	applyBareMapDefaults(&opts)
	var previousMap string
	if opts.Map || opts.MapAuto {
		var err error
		previousMap, _, err = previousSourceMap(css, opts)
		if err != nil {
			return nil, err
		}
	}
	mapEnabled := opts.Map || (opts.MapAuto && previousMap != "")
	resolveMapOutputMode(&opts, css, previousMap)
	res := &result.Result{}
	if !mapEnabled {
		if opts.PreserveAnnotation {
			res.CSS = css
		} else {
			res.CSS = stringifier.ClearSourceMapAnnotations(css)
		}
		return res, nil
	}

	stringified, err := stringifier.NoWorkWithSourceMap(css, previousMap, stringifier.SourceMapOptions{
		From:               opts.From,
		To:                 opts.To,
		MapFile:            opts.MapFile,
		SourceMapFrom:      opts.SourceMapFrom,
		SourcesContent:     opts.SourcesContent,
		Absolute:           opts.Absolute,
		PreserveAnnotation: opts.PreserveAnnotation,
	})
	if err != nil {
		return nil, err
	}
	res.CSS = stringified.CSS
	res.Map = stringified.Map
	applyMapAnnotation(res, opts)
	setResultMapFile(res, opts)
	return res, nil
}

// Stringify serializes an existing AST and owns all map output behavior,
// including inline/external selection and sourceMappingURL emission.
func Stringify(node ast.Node, opts Options) (*result.Result, error) {
	applyBareMapDefaults(&opts)
	res := &result.Result{}
	if !opts.Map && !opts.MapAuto {
		res.CSS = stringifier.Stringify(node)
		return res, nil
	}
	stringified, err := stringifier.StringifyWithSourceMap(node, stringifier.SourceMapOptions{
		From:               opts.From,
		To:                 opts.To,
		MapFile:            opts.MapFile,
		SourceMapFrom:      opts.SourceMapFrom,
		SourcesContent:     opts.SourcesContent,
		Absolute:           opts.Absolute,
		PreserveAnnotation: opts.PreserveAnnotation,
	})
	if err != nil {
		return nil, err
	}
	res.CSS = stringified.CSS
	res.Map = stringified.Map
	applyMapAnnotation(res, opts)
	setResultMapFile(res, opts)
	return res, nil
}

func applyMapAnnotation(res *result.Result, opts Options) {
	eol := stringifier.SourceMapEOL(res.CSS)
	if mapIsInline(opts) {
		encoded := base64.StdEncoding.EncodeToString([]byte(res.Map))
		res.CSS += eol + "/*# sourceMappingURL=data:application/json;base64," + encoded + " */"
		res.Map = ""
	} else if !opts.MapAnnotationDisabled {
		if annotation := resolvedMapAnnotation(opts); annotation != "" {
			res.CSS += eol + "/*# sourceMappingURL=" + annotation + " */"
		}
	}
}

func setResultMapFile(res *result.Result, opts Options) {
	if res.Map == "" {
		return
	}
	res.MapFile = resolvedMapFile(opts)
}

func resolvedMapFile(opts Options) string {
	if opts.MapFile != "" {
		return opts.MapFile
	}
	outputFile := opts.To
	if outputFile == "" {
		outputFile = opts.From
		if outputFile == "" {
			outputFile = "to.css"
		}
	}
	return outputFile + ".map"
}

// applyBareMapDefaults mirrors PostCSS `map: true`: when map generation is on
// but no inline/annotation output mode was chosen, default to an inline map.
// MapInline is a *bool so explicit false is distinct from unset.
func applyBareMapDefaults(opts *Options) {
	if !opts.Map {
		return
	}
	if opts.MapInline != nil || opts.MapInlineAuto || opts.MapAnnotationDisabled ||
		opts.MapAnnotationDefault || opts.MapAnnotation != "" || opts.PreserveAnnotation {
		return
	}
	opts.MapInline = boolPtr(true)
	opts.MapAnnotationDisabled = true
}

func resolveMapOutputMode(opts *Options, css, previousMap string) {
	if !opts.MapInlineAuto {
		return
	}
	inline := previousMap == "" || previousMapWasInline(css)
	opts.MapInline = boolPtr(inline)
	opts.MapAnnotationDisabled = inline
	opts.MapAnnotationDefault = !inline
}

func mapIsInline(opts Options) bool {
	return opts.MapInline != nil && *opts.MapInline
}

func boolPtr(v bool) *bool {
	return &v
}

func previousMapWasInline(css string) bool {
	matches := sourceMapAnnotationPattern.FindAllStringSubmatch(css, -1)
	if len(matches) == 0 {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(matches[len(matches)-1][1]), "data:")
}

func resolvedMapAnnotation(opts Options) string {
	if opts.MapAnnotation != "" {
		return opts.MapAnnotation
	}
	if !opts.MapAnnotationDefault {
		return ""
	}
	mapFile := opts.MapFile
	if mapFile == "" {
		mapFile = resolvedMapFile(opts)
	}
	if parsed, err := url.Parse(mapFile); err == nil && parsed.Scheme != "" && !utils.IsWindowsDrivePath(mapFile) {
		return path.Base(parsed.Path)
	}
	return path.Base(strings.ReplaceAll(mapFile, "\\", "/"))
}

func previousSourceMap(css string, opts Options) (string, string, error) {
	if opts.PreviousMapPath != "" {
		raw, err := readPreviousMapFile(opts.PreviousMapPath)
		if err != nil {
			return "", "", fmt.Errorf("Unable to load previous source map %s: %w", opts.PreviousMapPath, err)
		}
		return strings.TrimSpace(string(raw)), filepath.ToSlash(opts.PreviousMapPath), nil
	}
	if opts.PreviousMap != "" || opts.PreviousMapDisabled {
		return opts.PreviousMap, opts.PreviousMapURL, nil
	}
	matches := sourceMapAnnotationPattern.FindAllStringSubmatch(css, -1)
	if len(matches) == 0 {
		return "", "", nil
	}
	annotation := strings.TrimSpace(matches[len(matches)-1][1])
	if strings.HasPrefix(annotation, "data:") {
		decoded, err := decodeInlineSourceMap(annotation)
		if err != nil {
			return "", "", fmt.Errorf("invalid inline source map: %w", err)
		}
		return decoded, opts.From, nil
	}

	mapFile, ok := sourceMapFile(annotation, opts.From)
	if !ok || !strings.EqualFold(filepath.Ext(mapFile), ".map") {
		return "", "", nil
	}
	raw, err := readPreviousMapFile(mapFile)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", nil
		}
		return "", "", fmt.Errorf("read previous source map: %w", err)
	}
	raw = []byte(strings.TrimSpace(string(raw)))
	if !json.Valid(raw) {
		return "", "", nil
	}
	return string(raw), filepath.ToSlash(mapFile), nil
}

func decodeInlineSourceMap(annotation string) (string, error) {
	comma := strings.IndexByte(annotation, ',')
	if comma < 0 {
		return "", fmt.Errorf("missing data URI payload")
	}
	metadata, payload := annotation[:comma], annotation[comma+1:]
	if !strings.HasPrefix(strings.ToLower(metadata), "data:application/json") {
		return "", fmt.Errorf("unsupported media type")
	}
	if strings.HasSuffix(strings.ToLower(metadata), ";base64") {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return "", err
		}
		return string(decoded), nil
	}
	decoded, err := url.PathUnescape(payload)
	if err != nil {
		return "", err
	}
	return decoded, nil
}

func sourceMapFile(annotation, from string) (string, bool) {
	parsed, err := url.Parse(annotation)
	if err != nil {
		return "", false
	}
	if parsed.Scheme != "" && !utils.IsWindowsDrivePath(annotation) {
		return "", false
	}
	if fromURL, err := url.Parse(from); err == nil && fromURL.Scheme != "" && !utils.IsWindowsDrivePath(from) {
		if fromURL.Scheme != "file" {
			return "", false
		}
		from = filepath.FromSlash(fromURL.Path)
	}
	if utils.IsAbsoluteSourcePath(annotation) {
		return "", false
	}
	base := "."
	if from != "" {
		base = filepath.Dir(from)
	}
	candidate := filepath.Join(base, filepath.FromSlash(annotation))
	if !pathWithinBase(base, candidate) {
		return "", false
	}
	return candidate, true
}

func pathWithinBase(base, candidate string) bool {
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return false
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	if !relativePathWithin(baseAbs, candidateAbs) {
		return false
	}

	resolvedCandidate, err := filepath.EvalSymlinks(candidateAbs)
	if err != nil {
		return os.IsNotExist(err)
	}
	resolvedBase, err := filepath.EvalSymlinks(baseAbs)
	if err != nil {
		return false
	}
	return relativePathWithin(resolvedBase, resolvedCandidate)
}

func relativePathWithin(base, candidate string) bool {
	relative, err := filepath.Rel(base, candidate)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func readPreviousMapFile(filename string) ([]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("previous source map is not a regular file: %s", filename)
	}
	if info.Size() > maxPreviousMapBytes {
		return nil, fmt.Errorf("previous source map exceeds %d bytes: %s", maxPreviousMapBytes, filename)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxPreviousMapBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxPreviousMapBytes {
		return nil, fmt.Errorf("previous source map exceeds %d bytes: %s", maxPreviousMapBytes, filename)
	}
	return raw, nil
}

func walk(node ast.Node, res *result.Result, plugins []Plugin) error {
	if err := res.CheckContext(); err != nil {
		return err
	}
	ast.MarkClean(node)
	for _, plugin := range plugins {
		res.LastPlugin = plugin.Name
		if err := dispatchEnter(plugin, node, res); err != nil {
			return err
		}
		if detached(node) {
			return nil
		}
	}

	container, ok := node.(ast.Container)
	if ok {
		ast.MarkClean(node)
		if err := ast.Each(container, func(child ast.Node, _ int) error {
			if ast.IsClean(child) {
				return nil
			}
			return walk(child, res, plugins)
		}); err != nil {
			return err
		}
	}

	for _, plugin := range plugins {
		res.LastPlugin = plugin.Name
		if err := dispatchExit(plugin, node, res); err != nil {
			return err
		}
		if detached(node) {
			return nil
		}
	}

	return nil
}

func detached(node ast.Node) bool {
	switch node.(type) {
	case *ast.Root, *ast.Document:
		return false
	default:
		return node.Parent() == nil
	}
}

func mergeVisitors(base, prepared Visitor) Visitor {
	merged := base
	if prepared.Once != nil {
		merged.Once = prepared.Once
	}
	if prepared.OnceExit != nil {
		merged.OnceExit = prepared.OnceExit
	}
	if prepared.Document != nil {
		merged.Document = prepared.Document
	}
	if prepared.DocumentExit != nil {
		merged.DocumentExit = prepared.DocumentExit
	}
	if prepared.Root != nil {
		merged.Root = prepared.Root
	}
	if prepared.RootExit != nil {
		merged.RootExit = prepared.RootExit
	}
	if prepared.Rule != nil {
		merged.Rule = prepared.Rule
	}
	if prepared.RuleExit != nil {
		merged.RuleExit = prepared.RuleExit
	}
	if prepared.AtRule != nil {
		merged.AtRule = prepared.AtRule
	}
	if prepared.AtRuleNamed != nil {
		merged.AtRuleNamed = prepared.AtRuleNamed
	}
	if prepared.AtRuleExit != nil {
		merged.AtRuleExit = prepared.AtRuleExit
	}
	if prepared.AtRuleExitNamed != nil {
		merged.AtRuleExitNamed = prepared.AtRuleExitNamed
	}
	if prepared.Declaration != nil {
		merged.Declaration = prepared.Declaration
	}
	if prepared.DeclarationProp != nil {
		merged.DeclarationProp = prepared.DeclarationProp
	}
	if prepared.DeclarationExit != nil {
		merged.DeclarationExit = prepared.DeclarationExit
	}
	if prepared.DeclarationExitProp != nil {
		merged.DeclarationExitProp = prepared.DeclarationExitProp
	}
	if prepared.Comment != nil {
		merged.Comment = prepared.Comment
	}
	if prepared.CommentExit != nil {
		merged.CommentExit = prepared.CommentExit
	}
	return merged
}

func namedVisitor[T any](visitors map[string]T, name string) T {
	if visitor, ok := visitors["*"]; ok {
		return visitor
	}
	if visitor, ok := visitors[strings.ToLower(name)]; ok {
		return visitor
	}
	for key, visitor := range visitors {
		if strings.EqualFold(key, name) {
			return visitor
		}
	}
	var zero T
	return zero
}

func dispatchEnter(plugin Plugin, node ast.Node, res *result.Result) error {
	switch current := node.(type) {
	case *ast.Document:
		if plugin.Document != nil {
			return plugin.Document(current, res)
		}
	case *ast.Root:
		if plugin.Root != nil {
			return plugin.Root(current, res)
		}
	case *ast.Rule:
		if plugin.Rule != nil {
			return plugin.Rule(current, res)
		}
	case *ast.AtRule:
		if plugin.AtRule != nil {
			if err := plugin.AtRule(current, res); err != nil {
				return err
			}
		}
		if plugin.AtRuleNamed != nil {
			if handler := namedVisitor(plugin.AtRuleNamed, current.Name); handler != nil {
				return handler(current, res)
			}
		}
	case *ast.Declaration:
		if plugin.Declaration != nil {
			if err := plugin.Declaration(current, res); err != nil {
				return err
			}
		}
		if plugin.DeclarationProp != nil {
			if handler := namedVisitor(plugin.DeclarationProp, current.Prop); handler != nil {
				return handler(current, res)
			}
		}
	case *ast.Comment:
		if plugin.Comment != nil {
			return plugin.Comment(current, res)
		}
	}
	return nil
}

func dispatchExit(plugin Plugin, node ast.Node, res *result.Result) error {
	switch current := node.(type) {
	case *ast.Document:
		if plugin.DocumentExit != nil {
			return plugin.DocumentExit(current, res)
		}
	case *ast.Root:
		if plugin.RootExit != nil {
			return plugin.RootExit(current, res)
		}
	case *ast.Rule:
		if plugin.RuleExit != nil {
			return plugin.RuleExit(current, res)
		}
	case *ast.AtRule:
		if plugin.AtRuleExit != nil {
			if err := plugin.AtRuleExit(current, res); err != nil {
				return err
			}
		}
		if plugin.AtRuleExitNamed != nil {
			if handler := namedVisitor(plugin.AtRuleExitNamed, current.Name); handler != nil {
				return handler(current, res)
			}
		}
	case *ast.Declaration:
		if plugin.DeclarationExit != nil {
			if err := plugin.DeclarationExit(current, res); err != nil {
				return err
			}
		}
		if plugin.DeclarationExitProp != nil {
			if handler := namedVisitor(plugin.DeclarationExitProp, current.Prop); handler != nil {
				return handler(current, res)
			}
		}
	case *ast.Comment:
		if plugin.CommentExit != nil {
			return plugin.CommentExit(current, res)
		}
	}
	return nil
}

// MergeVisitors applies Prepare overrides with the same merge policy as Process.
func MergeVisitors(base, prepared Visitor) Visitor { return mergeVisitors(base, prepared) }
