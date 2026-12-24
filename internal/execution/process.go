package execution

import (
	"context"
	"errors"

	"github.com/postcss-go/postcss-go/internal/csserrors"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/internal/processor"
	"github.com/postcss-go/postcss-go/internal/result"
)

// Diagnostics describes the plan that actually ran. Callers can check it
// instead of inferring a silent mode change.
type Diagnostics struct {
	Mode    string   `json:"mode"`
	Plugins []string `json:"plugins"`
}

// Output is the CSS-only result of a native run. It does not include a root.
type Output struct {
	CSS         string
	Map         string
	MapFile     string
	Messages    []result.Message
	Diagnostics Diagnostics
}

// Process validates the plan, then runs it. Validation failures happen before
// factories and Prepare. A CSS syntax error is returned unchanged. Plugin
// failures and panics are structured native errors and are not retried.
func Process(registry *pluginregistry.Registry, css string, specs []Spec, opts processor.Options) (output *Output, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			output = nil
			if execution, ok := recovered.(*Error); ok {
				err = execution
				return
			}
			err = nativePanic("", "", recovered)
		}
	}()

	if opts.Context != nil && opts.Context.Err() != nil {
		return nil, NewError(CodeProcessCancelled, opts.Context.Err().Error()).withCause(opts.Context.Err())
	}
	plan, err := Compile(registry, ModeNative, specs)
	if err != nil {
		return nil, err
	}
	plugins, err := plan.instantiate()
	if err != nil {
		return nil, err
	}
	diagnostics := Diagnostics{Mode: plan.Mode, Plugins: plan.PluginNames()}
	if len(plugins) == 0 {
		processed, err := processor.NoWork(css, opts)
		if err != nil {
			var syntax *csserrors.SyntaxError
			if errors.As(err, &syntax) {
				return nil, err
			}
			return nil, pluginFailed("", "", err)
		}
		return &Output{
			CSS:         processed.CSS,
			Map:         processed.Map,
			MapFile:     processed.MapFile,
			Messages:    processed.AllMessages(),
			Diagnostics: diagnostics,
		}, nil
	}
	processed, err := processor.New(plugins...).Process(css, opts)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, NewError(CodeProcessCancelled, err.Error()).withCause(err)
		}
		var syntax *csserrors.SyntaxError
		if errors.As(err, &syntax) {
			return nil, err
		}
		if execution := asExecutionError(err); execution != nil {
			return nil, execution
		}
		return nil, pluginFailed("", "", err)
	}
	return &Output{
		CSS:         processed.CSS,
		Map:         processed.Map,
		MapFile:     processed.MapFile,
		Messages:    processed.AllMessages(),
		Diagnostics: diagnostics,
	}, nil
}
