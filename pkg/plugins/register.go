// Package plugins registers the native plugins compiled into this module.
// Importing it freezes the builtin registry. External callers should use pkg/api.
package plugins

import (
	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/internal/pluginregistry"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardcomments"
	"github.com/postcss-go/postcss-go/pkg/plugins/discardempty"
	"github.com/postcss-go/postcss-go/pkg/plugins/imports"
	"github.com/postcss-go/postcss-go/pkg/plugins/nested"
)

func init() {
	registry := pluginregistry.New()
	must(registry.Register(discardempty.Descriptor()))
	must(registry.Register(discardcomments.Descriptor()))
	must(registry.Register(nested.Descriptor()))
	must(registry.Register(imports.Descriptor()))
	registry.Freeze()
	execution.SetBuiltin(registry)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
