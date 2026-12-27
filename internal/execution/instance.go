package execution

import (
	"errors"
	"fmt"
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/csserrors"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
	"reflect"
	"sort"
)

// Instance owns per-run Prepare state. Hooks are called by one session owner.
type Instance struct {
	Plugin processor.Plugin
	Result *result.Result
	hooks  map[string]reflect.Value
}

func PrepareInstance(spec Spec, root *ast.Root) (instance *Instance, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nativePanic(spec.Name, "Prepare", r)
		}
	}()
	plan, err := Compile(Builtin(), ModeNative, []Spec{spec})
	if err != nil {
		return nil, err
	}
	plugins, err := plan.instantiate()
	if err != nil {
		return nil, err
	}
	plugin := plugins[0]
	res := &result.Result{Root: root, LastPlugin: plugin.Name}
	if plugin.Prepare != nil {
		plugin.Visitor = processor.MergeVisitors(plugin.Visitor, plugin.Prepare(res))
	}
	instance = &Instance{Plugin: plugin, Result: res, hooks: map[string]reflect.Value{}}
	visitor := reflect.ValueOf(plugin.Visitor)
	typ := visitor.Type()
	for n := 0; n < visitor.NumField(); n++ {
		field := visitor.Field(n)
		if field.IsNil() {
			continue
		}
		name := typ.Field(n).Name
		if field.Kind() == reflect.Map {
			switch name {
			case "AtRuleNamed":
				name = "AtRule"
			case "AtRuleExitNamed":
				name = "AtRuleExit"
			case "DeclarationProp":
				name = "Declaration"
			case "DeclarationExitProp":
				name = "DeclarationExit"
			}
			for _, key := range field.MapKeys() {
				fn := field.MapIndex(key)
				if !fn.IsNil() {
					instance.hooks[name+":"+key.String()] = fn
				}
			}
		} else {
			instance.hooks[name] = field
		}
	}
	if !plugin.Tracked {
		for event := range instance.hooks {
			if event != "Once" && event != "OnceExit" {
				return nil, NewError(CodeUntrackedNativeMutation, "mixed per-node hooks require a tracked plugin")
			}
		}
	}
	return instance, nil
}
func (i *Instance) Events() []string {
	out := []string{}
	for name := range i.hooks {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
func (i *Instance) Invoke(event string, node ast.Node) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nativePanic(i.Plugin.Name, event, r)
		}
	}()
	fn, ok := i.hooks[event]
	if !ok {
		return fmt.Errorf("unregistered native hook %q", event)
	}
	value := reflect.ValueOf(node)
	if !value.Type().AssignableTo(fn.Type().In(0)) {
		return fmt.Errorf("invalid node for native hook %s", event)
	}
	returned := fn.Call([]reflect.Value{value, reflect.ValueOf(i.Result)})
	if !returned[0].IsNil() {
		cause := returned[0].Interface().(error)
		// Keep syntax errors (e.g. from an imported file) recognizable to hosts.
		var syntaxError *csserrors.SyntaxError
		if errors.As(cause, &syntaxError) {
			return cause
		}
		return pluginFailed(i.Plugin.Name, event, cause)
	}
	return nil
}
