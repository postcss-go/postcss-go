package plugins

import (
	"testing"

	"github.com/postcss-go/postcss-go/internal/execution"
)

func TestBuiltinRegistryIsFrozenAndComplete(t *testing.T) {
	registry := execution.Builtin()
	for _, name := range []string{"@postcss-go/discard-empty", "@postcss-go/discard-comments", "@postcss-go/nested", "@postcss-go/import"} {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("missing %s", name)
		}
	}
	must(nil)
	defer func() {
		if recover() == nil {
			t.Fatal("must should panic")
		}
	}()
	must(errString("register"))
}

type errString string

func (e errString) Error() string { return string(e) }
