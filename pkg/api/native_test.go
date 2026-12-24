package api_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/postcss-go/postcss-go/pkg/api"
)

func TestNativeErrorIsAccessibleToGoCallers(t *testing.T) {
	_, err := api.ProcessNative("a{}", []api.NativePluginSpec{{Name: "missing"}}, api.ProcessOptions{})
	var native *api.NativeExecutionError
	if !errors.As(err, &native) || native.Code != "UNKNOWN_NATIVE_PLUGIN" || native.Plugin != "missing" {
		t.Fatalf("unexpected native error: %v", err)
	}
}

func TestProcessNativeMatchesPluginConstructors(t *testing.T) {
	css := "/*! keep */\n/* drop */\na { color: red; }\nb { }\n"
	direct, err := api.New(api.DiscardComments(api.DiscardCommentsOptions{}), api.DiscardEmpty()).Process(css)
	if err != nil {
		t.Fatal(err)
	}
	native, err := api.ProcessNative(css, []api.NativePluginSpec{
		{Name: api.DiscardCommentsName, Version: api.DiscardCommentsVersion},
		{Name: api.DiscardEmptyName},
	}, api.ProcessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if native.CSS != direct.CSS {
		t.Fatalf("native %q direct %q", native.CSS, direct.CSS)
	}
	if strings.Contains(native.CSS, "drop") || strings.Contains(native.CSS, "b {") {
		t.Fatalf("unexpected css %q", native.CSS)
	}
	if native.Diagnostics.Mode != "native" || len(native.Diagnostics.Plugins) != 2 {
		t.Fatalf("diagnostics = %#v", native.Diagnostics)
	}
	defaults, err := api.NativeDefaults(api.DiscardCommentsName)
	if err != nil {
		t.Fatal(err)
	}
	if defaults["removeAll"] != false || defaults["removeAllButFirst"] != false {
		t.Fatalf("defaults = %#v", defaults)
	}
	manifest := api.NativeManifest()
	if len(manifest) < 4 {
		t.Fatalf("manifest = %#v", manifest)
	}
	if err := api.ValidateNative([]api.NativePluginSpec{{Name: api.DiscardEmptyName}}); err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateNative([]api.NativePluginSpec{{Name: "missing"}}); err == nil {
		t.Fatal("expected unknown plugin")
	}
	if _, err := api.NativeDefaults("missing"); err == nil {
		t.Fatal("expected missing defaults")
	}
}

func BenchmarkNativeP1(b *testing.B) {
	css := strings.Repeat("/*! keep */\n/* drop */\na { color: red; }\nb { }\n", 40)
	specs := []api.NativePluginSpec{
		{Name: api.DiscardCommentsName},
		{Name: api.DiscardEmptyName},
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := api.ProcessNative(css, specs, api.ProcessOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
