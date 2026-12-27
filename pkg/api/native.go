package api

import (
	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardcomments"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"

	_ "github.com/postcss-go/postcss-go/pkg/plugins"
)

const (
	// DiscardEmptyName is the builtin empty-rule plugin.
	DiscardEmptyName = discardempty.Name
	// DiscardEmptyVersion is the builtin implementation version.
	DiscardEmptyVersion = discardempty.Version
	// DiscardCommentsName is the builtin comment plugin.
	DiscardCommentsName = discardcomments.Name
	// DiscardCommentsVersion is the builtin implementation version.
	DiscardCommentsVersion = discardcomments.Version
)

// NativePluginSpec selects one compiled native plugin. Version is optional and,
// when set, must match the registered implementation exactly.
type NativePluginSpec struct {
	Name    string
	Version string
	Options map[string]any
}

// NativeExecutionError exposes structured plugin failures to external Go
// callers without requiring access to an internal package. Use errors.As.
type NativeExecutionError = execution.Error

// DiscardCommentsOptions is the JSON option set for the comment plugin.
// A remove function is not supported.
type DiscardCommentsOptions struct {
	RemoveAll         bool
	RemoveAllButFirst bool
}

// NativeDiagnostics identifies the execution plan that ran.
type NativeDiagnostics struct {
	Mode    string
	Plugins []string
}

// NativeOutput is the CSS-only result of a native plugin chain.
// It intentionally has no root: the Go AST is not reparsed into a public tree.
type NativeOutput struct {
	CSS         string
	Map         string
	MapFile     string
	Messages    []Message
	Diagnostics NativeDiagnostics
}

// DiscardEmpty returns the builtin empty-node plugin.
func DiscardEmpty() Plugin { return discardempty.Plugin() }

// DiscardComments returns the builtin comment plugin.
func DiscardComments(opts DiscardCommentsOptions) Plugin {
	return discardcomments.Plugin(discardcomments.Options{
		RemoveAll:         opts.RemoveAll,
		RemoveAllButFirst: opts.RemoveAllButFirst,
	})
}

// ProcessNative runs a CSS-only native plugin chain. Staged and compat
// execution are not available on this entry.
func ProcessNative(css string, specs []NativePluginSpec, opts ProcessOptions) (*NativeOutput, error) {
	converted := make([]execution.Spec, len(specs))
	for index, spec := range specs {
		converted[index] = execution.Spec{
			Kind:    "native",
			Name:    spec.Name,
			Version: spec.Version,
			Options: spec.Options,
		}
	}
	output, err := execution.Process(execution.Builtin(), css, converted, opts)
	if err != nil {
		return nil, err
	}
	return &NativeOutput{
		CSS:      output.CSS,
		Map:      output.Map,
		MapFile:  output.MapFile,
		Messages: output.Messages,
		Diagnostics: NativeDiagnostics{
			Mode:    output.Diagnostics.Mode,
			Plugins: output.Diagnostics.Plugins,
		},
	}, nil
}

// NativeDefaults returns a copy of the registered default options for name.
func NativeDefaults(name string) (map[string]any, error) {
	return execution.Builtin().Defaults(name)
}

// NativeManifest reports the compiled plugin set and exact versions.
func NativeManifest() []NativePluginInfo {
	registry := execution.Builtin()
	out := make([]NativePluginInfo, 0)
	for _, name := range registry.Names() {
		d, _ := registry.Lookup(name)
		out = append(out, NativePluginInfo{Name: d.Name, Version: d.Version, UpstreamPackage: d.UpstreamPackage, UpstreamVersion: d.UpstreamVersion, Differences: d.Differences, Defaults: d.Defaults, Modes: d.Modes, RequiresFilesystem: d.RequiresFilesystem})
	}
	return out
}

type NativePluginInfo struct {
	RequiresFilesystem bool           `json:"requiresFilesystem"`
	Name               string         `json:"name"`
	Version            string         `json:"version"`
	UpstreamPackage    string         `json:"upstreamPackage,omitempty"`
	UpstreamVersion    string         `json:"upstreamVersion,omitempty"`
	Differences        []string       `json:"differences,omitempty"`
	Defaults           map[string]any `json:"defaults"`
	Modes              []string       `json:"modes"`
}

func ValidateNative(specs []NativePluginSpec) error {
	converted := make([]execution.Spec, len(specs))
	for i, s := range specs {
		converted[i] = execution.Spec{Name: s.Name, Version: s.Version, Options: s.Options}
	}
	_, err := execution.Compile(execution.Builtin(), execution.ModeNative, converted)
	return err
}
