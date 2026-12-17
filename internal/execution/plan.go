package execution

import (
	"fmt"
	"runtime"

	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

const (
	ModeNative = "native"
	ModeStaged = "staged"
	ModeCompat = "compat"
)

// Spec is one native plugin request. Version is an exact implementation
// assertion; an empty version accepts the registered implementation.
type Spec struct {
	Kind    string         `json:"kind,omitempty"`
	Name    string         `json:"name"`
	Version string         `json:"version,omitempty"`
	Options map[string]any `json:"options,omitempty"`
}

// Plan is an immutable native execution plan. Instances are created from it
// per run so Prepare state is not shared across files.
type Plan struct {
	Mode    string
	Plugins []plannedPlugin
}

type plannedPlugin struct {
	Name    string
	Version string
	Options map[string]any
	Factory func(map[string]any) (processor.Plugin, error)
}

// Compile validates mode, registry membership, versions, and options.
// It does not call plugin factories or Prepare.
func Compile(registry *pluginregistry.Registry, mode string, specs []Spec) (*Plan, error) {
	if registry == nil {
		return nil, NewError(CodeUnsupportedCapability, "native plugin registry is unavailable")
	}
	if mode == "" {
		mode = ModeNative
	}
	if mode != ModeNative {
		return nil, &Error{
			Code:    CodeUnsupportedExecutionMode,
			Message: fmt.Sprintf("%s execution is not available; it is not downgraded to staged or native", mode),
		}
	}
	planned := make([]plannedPlugin, 0, len(specs))
	for index, spec := range specs {
		path := fmt.Sprintf("plugins[%d]", index)
		if spec.Kind != "" && spec.Kind != "native" {
			return nil, invalidOptions(path+".kind", "native execution only accepts kind native")
		}
		if spec.Name == "" {
			return nil, invalidOptions(path+".name", "native plugin name is required")
		}
		descriptor, ok := registry.Lookup(spec.Name)
		if !ok {
			return nil, &Error{
				Code:    CodeUnknownNativePlugin,
				Message: fmt.Sprintf("unknown native plugin %q", spec.Name),
				Plugin:  spec.Name,
				Path:    path + ".name",
			}
		}
		if spec.Version != "" && spec.Version != descriptor.Version {
			return nil, &Error{
				Code: CodePluginVersionMismatch,
				Message: fmt.Sprintf(
					"native plugin %s version %s does not match registered %s",
					spec.Name, spec.Version, descriptor.Version,
				),
				Plugin: spec.Name,
				Path:   path + ".version",
			}
		}
		if !supportsMode(descriptor.Modes, ModeNative) {
			return nil, &Error{
				Code:    CodeUnsupportedCapability,
				Message: fmt.Sprintf("native plugin %s does not support native execution", spec.Name),
				Plugin:  spec.Name,
			}
		}
		if descriptor.RequiresFilesystem && runtime.GOOS == "js" {
			return nil, NewError(CodeUnsupportedCapability, "filesystem plugins are unavailable in WASM")
		}
		if !descriptor.Synchronous {
			return nil, &Error{
				Code:    CodeAsyncPluginInSyncProcess,
				Message: fmt.Sprintf("native plugin %s does not support synchronous execution", spec.Name),
				Plugin:  spec.Name,
			}
		}
		options, err := normalizeOptions(path+".options", descriptor, spec.Options)
		if err != nil {
			return nil, err
		}
		planned = append(planned, plannedPlugin{
			Name:    descriptor.Name,
			Version: descriptor.Version,
			Options: options,
			Factory: descriptor.Factory,
		})
	}
	return &Plan{Mode: ModeNative, Plugins: planned}, nil
}

// PluginNames returns the planned plugin names in execution order.
func (p *Plan) PluginNames() []string {
	if p == nil {
		return nil
	}
	names := make([]string, len(p.Plugins))
	for index, plugin := range p.Plugins {
		names[index] = plugin.Name
	}
	return names
}

func (p *Plan) instantiate() ([]processor.Plugin, error) {
	plugins := make([]processor.Plugin, 0, len(p.Plugins))
	for _, planned := range p.Plugins {
		plugin, err := planned.Factory(cloneOptions(planned.Options))
		if err != nil {
			if execution := asExecutionError(err); execution != nil {
				if execution.Plugin == "" {
					execution.Plugin = planned.Name
				}
				return nil, execution
			}
			return nil, invalidOptions("plugins", err.Error())
		}
		plugin.Name = planned.Name
		plugins = append(plugins, guardPlugin(plugin))
	}
	return plugins, nil
}

func supportsMode(modes []string, mode string) bool {
	for _, candidate := range modes {
		if candidate == mode {
			return true
		}
	}
	return false
}

func normalizeOptions(path string, descriptor pluginregistry.Descriptor, provided map[string]any) (map[string]any, error) {
	allowed := map[string]pluginregistry.OptionField{}
	for _, field := range descriptor.Options {
		allowed[field.Name] = field
	}
	merged := cloneOptions(descriptor.Defaults)
	for key, value := range provided {
		field, ok := allowed[key]
		if !ok {
			return nil, invalidOptions(path+"."+key, fmt.Sprintf("unknown option %q", key))
		}
		normalized, err := coerceOption(path+"."+key, field, value)
		if err != nil {
			return nil, err
		}
		merged[key] = normalized
	}
	for _, field := range descriptor.Options {
		if _, ok := merged[field.Name]; ok {
			continue
		}
		if field.Kind == pluginregistry.OptionBool && !field.AllowFalse {
			merged[field.Name] = false
		}
	}
	return merged, nil
}

func coerceOption(path string, field pluginregistry.OptionField, value any) (any, error) {
	switch field.Kind {
	case pluginregistry.OptionBool:
		boolean, ok := value.(bool)
		if !ok {
			return nil, invalidOptions(path, fmt.Sprintf("option %s must be a boolean, got %s", field.Name, jsonKind(value)))
		}
		if field.AllowFalse && boolean {
			return nil, invalidOptions(path, fmt.Sprintf("option %s only accepts false; functions are not available in native execution", field.Name))
		}
		return boolean, nil
	default:
		return nil, invalidOptions(path, "unsupported option type")
	}
}

func jsonKind(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return fmt.Sprintf("%T", value)
	}
}

func cloneOptions(input map[string]any) map[string]any {
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = value
	}
	return cloned
}

func guardPlugin(plugin processor.Plugin) processor.Plugin {
	plugin.Visitor = guardVisitor(plugin.Name, plugin.Visitor)
	if plugin.Prepare != nil {
		prepare := plugin.Prepare
		name := plugin.Name
		plugin.Prepare = func(res *result.Result) (visitor processor.Visitor) {
			defer func() {
				if recovered := recover(); recovered != nil {
					panic(nativePanic(name, "Prepare", recovered))
				}
			}()
			return guardVisitor(name, prepare(res))
		}
	}
	return plugin
}

func guardVisitor(name string, visitor processor.Visitor) processor.Visitor {
	visitor.Once = guardRoot(name, "Once", visitor.Once)
	visitor.OnceExit = guardRoot(name, "OnceExit", visitor.OnceExit)
	visitor.Document = guardDocument(name, "Document", visitor.Document)
	visitor.DocumentExit = guardDocument(name, "DocumentExit", visitor.DocumentExit)
	visitor.Root = guardRoot(name, "Root", visitor.Root)
	visitor.RootExit = guardRoot(name, "RootExit", visitor.RootExit)
	visitor.Rule = guardRule(name, "Rule", visitor.Rule)
	visitor.RuleExit = guardRule(name, "RuleExit", visitor.RuleExit)
	visitor.AtRule = guardAtRule(name, "AtRule", visitor.AtRule)
	visitor.AtRuleExit = guardAtRule(name, "AtRuleExit", visitor.AtRuleExit)
	visitor.AtRuleNamed = guardAtRuleMap(name, "AtRule", visitor.AtRuleNamed)
	visitor.AtRuleExitNamed = guardAtRuleMap(name, "AtRuleExit", visitor.AtRuleExitNamed)
	visitor.Declaration = guardDecl(name, "Declaration", visitor.Declaration)
	visitor.DeclarationExit = guardDecl(name, "DeclarationExit", visitor.DeclarationExit)
	visitor.DeclarationProp = guardDeclMap(name, "Declaration", visitor.DeclarationProp)
	visitor.DeclarationExitProp = guardDeclMap(name, "DeclarationExit", visitor.DeclarationExitProp)
	visitor.Comment = guardComment(name, "Comment", visitor.Comment)
	visitor.CommentExit = guardComment(name, "CommentExit", visitor.CommentExit)
	return visitor
}

func guardRoot(name, event string, fn func(*ast.Root, *result.Result) error) func(*ast.Root, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(root *ast.Root, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(root, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardDocument(name, event string, fn func(*ast.Document, *result.Result) error) func(*ast.Document, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(document *ast.Document, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(document, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardRule(name, event string, fn func(*ast.Rule, *result.Result) error) func(*ast.Rule, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(rule *ast.Rule, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(rule, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardAtRule(name, event string, fn func(*ast.AtRule, *result.Result) error) func(*ast.AtRule, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(atRule *ast.AtRule, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(atRule, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardDecl(name, event string, fn func(*ast.Declaration, *result.Result) error) func(*ast.Declaration, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(decl *ast.Declaration, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(decl, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardComment(name, event string, fn func(*ast.Comment, *result.Result) error) func(*ast.Comment, *result.Result) error {
	if fn == nil {
		return nil
	}
	return func(comment *ast.Comment, res *result.Result) (err error) {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = nativePanic(name, event, recovered)
			}
		}()
		if callErr := fn(comment, res); callErr != nil {
			return pluginFailed(name, event, callErr)
		}
		return nil
	}
}

func guardAtRuleMap(name, event string, visitors map[string]func(*ast.AtRule, *result.Result) error) map[string]func(*ast.AtRule, *result.Result) error {
	if len(visitors) == 0 {
		return visitors
	}
	guarded := make(map[string]func(*ast.AtRule, *result.Result) error, len(visitors))
	for key, fn := range visitors {
		guarded[key] = guardAtRule(name, event, fn)
	}
	return guarded
}

func guardDeclMap(name, event string, visitors map[string]func(*ast.Declaration, *result.Result) error) map[string]func(*ast.Declaration, *result.Result) error {
	if len(visitors) == 0 {
		return visitors
	}
	guarded := make(map[string]func(*ast.Declaration, *result.Result) error, len(visitors))
	for key, fn := range visitors {
		guarded[key] = guardDecl(name, event, fn)
	}
	return guarded
}
