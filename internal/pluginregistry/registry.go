// Package pluginregistry maps native plugin names to descriptors, option
// checks, and factories. It creates plugins that were compiled into the
// process; it does not download or compile code.
package pluginregistry

import (
	"fmt"
	"sort"
	"sync"

	"github.com/postcss-go/postcss-go/internal/processor"
)

// OptionKind is the JSON type accepted for one plugin option.
type OptionKind string

const (
	OptionBool OptionKind = "bool"
)

// OptionField describes one accepted option. Unknown fields are rejected.
type OptionField struct {
	Name string
	Kind OptionKind
	// AllowFalse reports that the boolean false is the only accepted value.
	// True is rejected. Used for options whose upstream form is a function.
	AllowFalse bool
}

// Descriptor is the static description of one compiled native plugin.
type Descriptor struct {
	Name               string
	Version            string
	UpstreamPackage    string
	UpstreamVersion    string
	Differences        []string
	Defaults           map[string]any
	Modes              []string
	RequiresFilesystem bool
	Synchronous        bool
	Options            []OptionField
	Factory            func(options map[string]any) (processor.Plugin, error)
}

// Registry is safe for concurrent reads after Freeze.
type Registry struct {
	mu      sync.RWMutex
	frozen  bool
	plugins map[string]Descriptor
}

// New returns an empty mutable registry.
func New() *Registry {
	return &Registry{plugins: map[string]Descriptor{}}
}

// Register adds a plugin. Names must be unique. A frozen registry rejects
// further changes.
func (r *Registry) Register(descriptor Descriptor) error {
	if descriptor.Name == "" || descriptor.Version == "" || descriptor.Factory == nil {
		return fmt.Errorf("native plugin descriptor requires name, version, and factory")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		return fmt.Errorf("native plugin registry is frozen")
	}
	if _, exists := r.plugins[descriptor.Name]; exists {
		return fmt.Errorf("native plugin %q is already registered", descriptor.Name)
	}
	r.plugins[descriptor.Name] = cloneDescriptor(descriptor)
	return nil
}

// Freeze makes the registry immutable. Later lookups take the read lock only.
func (r *Registry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen = true
}

// Lookup returns a descriptor by its namespaced name.
func (r *Registry) Lookup(name string) (Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	descriptor, ok := r.plugins[name]
	return cloneDescriptor(descriptor), ok
}

// Defaults returns a copy of the plugin's default options.
func (r *Registry) Defaults(name string) (map[string]any, error) {
	descriptor, ok := r.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("unknown native plugin %q", name)
	}
	return cloneMap(descriptor.Defaults), nil
}

// Names returns registered plugin names in sorted order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.plugins))
	for name := range r.plugins {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func cloneMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = value
	}
	return cloned
}

// Option defaults are scalar booleans. Copy all mutable descriptor collections
// so callers cannot change a frozen registry through aliases.
func cloneDescriptor(input Descriptor) Descriptor {
	input.Defaults = cloneMap(input.Defaults)
	input.Differences = append([]string(nil), input.Differences...)
	input.Modes = append([]string(nil), input.Modes...)
	input.Options = append([]OptionField(nil), input.Options...)
	return input
}
