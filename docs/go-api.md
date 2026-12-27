# Go API

The public Go library lives at `github.com/postcss-go/postcss-go/pkg/api`. It
provides CSS parsing, AST mutation, traversal, stringifying, source maps, and
Go-native plugins.

> **Experimental:** APIs and behavior may change while the project remains in
> v0.

## Requirements

- Go 1.25+

## Install

```bash
go get github.com/postcss-go/postcss-go/pkg/api@v0.0.6
```

## Quick start

```go
package main

import (
	"fmt"
	"log"

	postcss "github.com/postcss-go/postcss-go/pkg/api"
)

func main() {
	root, err := postcss.Parse(".btn { color: red; }")
	if err != nil {
		log.Fatal(err)
	}

	result, err := postcss.New().Process(postcss.Stringify(root), postcss.ProcessOptions{
		From: "input.css",
		To:   "output.css",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(result.CSS)
}
```

## Go plugins

Go plugins use the `Plugin` and `Visitor` types. Visitors run during the
processor lifecycle (`Once`, node enter/exit hooks, `OnceExit`).

```go
processor := postcss.New(postcss.Plugin{
	Name: "uppercase-props",
	Visitor: postcss.Visitor{
		Declaration: func(decl *postcss.Declaration, _ *postcss.Result) error {
			decl.Prop = strings.ToUpper(decl.Prop)
			return nil
		},
	},
})

result, err := processor.Process(".btn { color: red; }")
```

## Capabilities

| Capability                      | Go API             | npm `@postcss-go/core`                |
| ------------------------------- | ------------------ | ------------------------------------- |
| Parse / stringify               | Yes                | Yes                                   |
| Source maps                     | Yes                | Yes                                   |
| Go-native plugins               | Yes                | Compiled builtins via `processNative` |
| JavaScript PostCSS plugins      | No                 | Yes                                   |
| CLI                             | JSON native runner | Node config runner                    |
| Webpack / Rspack / Vite loaders | No                 | Yes                                   |
| Browser WASM                    | No                 | Yes                                   |

## Documentation

For a CSS-only builtin plugin chain, use `api.ProcessNative`. It accepts plugin
names, exact optional implementation versions, and JSON-compatible options;
the result has CSS, maps, messages, and execution diagnostics without a root.
`api.DiscardComments` and `api.DiscardEmpty` also return Go plugins for `api.New`.
An existing parsed root can be processed with `Processor.ProcessRoot` without
reparsing; previous mappings must already be attached to that root's inputs.
See [native plugins](native-plugins.md) for supported options and differences.

- [pkg.go.dev](https://pkg.go.dev/github.com/postcss-go/postcss-go/pkg/api)
- [Architecture](architecture.md)

## Releases

Go module versions use standard semver Git tags (`v0.0.x`) aligned with
`@postcss-go/core` npm releases. The first public Go release was `v0.0.5`.
After a release PR is merged, the release workflow publishes npm packages and
pushes the matching Go tag. If npm has already shipped the version, merging
Go API changes to `main` still pushes the missing Go tag via the Go module
release workflow.

## Tracked plugins and portable messages

`api.TrackedPlugin` opts into dirty-node revisits. Its callbacks receive `NodeView`
and `PluginContext`; `Set`, `Append`, `Remove` and `Clone` track edits. Same-value
`Set` calls do not request revisits. Filtered declarations and at-rules use
`DeclarationProp`, `DeclarationExitProp`, `AtRuleNamed`, and `AtRuleExitNamed`.
Use lowercase filter keys; `*` is the generic listener.

Legacy `api.Plugin` keeps its single traversal behavior. Its exported AST fields
remain writable; direct field writes do not provide a tracked mutation contract.
Do not mark a plugin tracked unless every edit uses the tracked operations.

`Result.Emit(api.Message{...})` adds portable warning, dependency, directory
and asset messages. `AllMessages()` returns their ordered stream, reconciled
with legacy `Warn`/`Messages`. The existing `Warnings()` API remains available.
Asset bytes serialize as base64 with `encoding: "base64"`.

`ProcessOptions.Context` cancels native work at lifecycle/traversal boundaries.
`go build -o postcss-go-native ./cmd/postcss-go` builds a standalone runner;
see [native plugins](native-plugins.md) for its JSON configuration.
