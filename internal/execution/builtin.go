package execution

import "github.com/postcss-go/postcss-go/internal/pluginregistry"

var builtin *pluginregistry.Registry

// SetBuiltin installs the process-wide native plugin registry.
func SetBuiltin(registry *pluginregistry.Registry) {
	builtin = registry
}

// Builtin returns the process-wide registry. It is nil until plugins are registered.
func Builtin() *pluginregistry.Registry {
	return builtin
}
