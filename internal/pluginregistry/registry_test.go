package pluginregistry

import (
	"testing"

	"github.com/postcss-go/postcss-go/internal/processor"
)

func TestRegistryRejectsDuplicatesAndFreeze(t *testing.T) {
	registry := New()
	descriptor := Descriptor{
		Name:    "demo",
		Version: "1.0.0",
		Factory: func(map[string]any) (processor.Plugin, error) {
			return processor.Plugin{Name: "demo"}, nil
		},
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err == nil {
		t.Fatal("duplicate registration should fail")
	}
	registry.Freeze()
	if err := registry.Register(Descriptor{
		Name:    "other",
		Version: "1.0.0",
		Factory: descriptor.Factory,
	}); err == nil {
		t.Fatal("frozen registry should reject registration")
	}
	if _, ok := registry.Lookup("demo"); !ok {
		t.Fatal("missing demo")
	}
	if got := registry.Names(); len(got) != 1 || got[0] != "demo" {
		t.Fatalf("names = %#v", got)
	}
}

func TestRegistryOwnsDescriptorCollections(t *testing.T) {
	r := New()
	d := Descriptor{Name: "demo", Version: "1", Modes: []string{"native"}, Defaults: map[string]any{"enabled": false}, Options: []OptionField{{Name: "enabled", Kind: OptionBool}}, Factory: func(map[string]any) (processor.Plugin, error) { return processor.Plugin{}, nil }}
	if err := r.Register(d); err != nil {
		t.Fatal(err)
	}
	r.Freeze()
	d.Modes[0] = "compat"
	d.Defaults["enabled"] = true
	d.Options[0].Name = "changed"
	first, _ := r.Lookup("demo")
	if first.Modes[0] != "native" || first.Defaults["enabled"] != false || first.Options[0].Name != "enabled" {
		t.Fatalf("registration aliases descriptor: %#v", first)
	}
	first.Modes[0] = "staged"
	first.Defaults["enabled"] = true
	second, _ := r.Lookup("demo")
	if second.Modes[0] != "native" || second.Defaults["enabled"] != false {
		t.Fatalf("lookup aliases registry: %#v", second)
	}
}
