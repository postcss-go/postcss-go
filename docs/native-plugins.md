# Native plugins and execution modes

Native plugins are written in Go and compiled into the host. They are not Go
compiled to JavaScript, npm modules loaded by Go, or Go `.so` plugins. Node is
needed only for the JS host; the standalone Go runner has no Node dependency.
The design and acceptance checklist are in [native-plugin-spec.md](native-plugin-spec.md).

## Execution matrix

| Host                    | Native CSS-only | Staged        | Compat        | Filesystem import         |
| ----------------------- | --------------- | ------------- | ------------- | ------------------------- |
| Go API / standalone CLI | Yes             | No JS runtime | No JS runtime | Yes                       |
| Node addon              | Sync / async    | Async         | Async         | Yes                       |
| Browser Worker / WASM   | Async           | Not exposed   | Not exposed   | Rejected before execution |

`native` performs parse, plugins and stringify in Go without constructing a JS
AST. `staged` finishes each explicitly listed group before the next group.
`compat` places native hooks in the same event lifecycle as JS plugins. These
modes are intentionally different; neither errors nor unsupported capabilities
cause a task to be retried in another mode.

Mixed modes reuse one Go AST session. There is no intermediate CSS
stringification or reparsing. Existing JS wrappers keep their identity and
custom properties when native hooks edit their nodes. Pending JS edits are
flushed before native callbacks, and native changes are visible before the
next JS callback. Sessions and per-input plugin instances are released on
success and failure. Returned results contain CSS, optional map, messages and
diagnostics; no root is returned. Portable warnings do not retain session nodes.

## Node API

```ts
import { nativePlugin, processNative, processNativeSync, processPipeline } from '@postcss-go/core';

const plugins = [
  nativePlugin('@postcss-go/discard-comments'),
  nativePlugin('@postcss-go/discard-empty'),
];
const output = await processNative(css, { plugins, from: 'input.css', to: 'out.css' });
const syncOutput = processNativeSync(css, { plugins });

const mixed = await processPipeline(css, {
  mode: 'staged',
  stages: [
    { kind: 'native', plugins },
    { kind: 'js', plugins: [myJavaScriptPlugin] },
  ],
});
const compatible = await processPipeline(css, {
  mode: 'compat',
  plugins: [myJavaScriptPlugin, ...plugins],
});
```

Specs must be created by `nativePlugin(name, options?, exactVersion?)`. Options
are copied and deeply frozen. Cycles, accessors, non-plain objects, callbacks
and non-JSON values are rejected. Shared JSON subobjects are allowed. Unknown
names, mismatched implementation versions and invalid options fail before
plugin callbacks. Custom parser/syntax/stringifier and map annotation callbacks
are rejected. A previous-map function is materialized once by the JS host.

`NativeExecutionError` includes stable `code`, `plugin`, `event` and `path`
fields when applicable. Root parse errors retain `CssSyntaxError` positions.
JS plugin exceptions propagate without fallback. Bulk Node calls are not
interruptible by an AbortSignal; Go callers can use `ProcessOptions.Context`.

The compiled set is available from `@postcss-go/core/native-plugins.json`.
`requiresFilesystem` identifies plugins unavailable in browser WASM; `modes`
describes Node modes, not a promise that every host provides a JS runtime.

## Go API and CLI

```go
output, err := api.ProcessNative(css, []api.NativePluginSpec{
    {Name: api.DiscardCommentsName},
    {Name: api.DiscardEmptyName},
}, api.ProcessOptions{})
```

`api.New(...).ProcessRoot(root, options)` processes an existing Go AST.
`api.TrackedPlugin` provides tracked `NodeView` edits and generic/filtered
visitors with mutation-driven revisits. Legacy plugins keep their single
traversal behavior. See [Go API](go-api.md) for the migration contract.

```sh
go build -trimpath -o postcss-go-native ./cmd/postcss-go
./postcss-go-native --list-plugins
./postcss-go-native --config native.json --map --output out.css input.css
cat input.css | ./postcss-go-native --config native.json --from input.css
```

`native.json`:

```json
{
  "plugins": [
    { "name": "@postcss-go/import", "version": "0.1.0" },
    { "name": "@postcss-go/discard-comments", "options": { "removeAll": true } },
    { "name": "@postcss-go/discard-empty" }
  ]
}
```

The Go CLI accepts JSON, not `postcss.config.js`. Diagnostics and ordered plugin
messages go to stderr; CSS goes to stdout or `--output`. Maps are external with
an output file and inline with stdout. `--assets-dir` explicitly enables asset
output; asset paths must remain inside that directory. Interrupts cancel at
native lifecycle/traversal boundaries. The existing npm `postcss-go` CLI keeps
its JS config support and also accepts a config `pipeline`.

Webpack, Rspack and Vite accept a top-level `pipeline` or a config `pipeline`.
They forward dependencies to watch, maps to the next tool, warnings and assets
to their host. Pipeline processing does not emit fake AST metadata.

## Shipped plugins (implementation version 0.1.0)

### `@postcss-go/discard-empty`

Tracks `postcss-discard-empty` 9.0.3. No options. Removes empty rules,
declarations except custom properties, and empty at-rules. Named empty layers
are removed only after a non-empty occurrence of that name. Comment-only
rules remain. Difference: upstream `removal` messages are not emitted.

### `@postcss-go/discard-comments`

Tracks the important-comment policy of `postcss-discard-comments` 9.0.3.
Default keeps `/*! ... */`. `removeAll: true` removes all comments;
`removeAllButFirst: true` keeps the first important comment. `remove: false`
is accepted; callbacks and `remove: true` are rejected.

Quoted content is preserved. Comments in selectors, values and at-rule params
are handled without inserting descendant combinators. Comment-free whitespace
is retained instead of being normalized through PostCSS `list.space`. This is
a namespaced implementation with declared differences, not a drop-in claim.

### `@postcss-go/nested`

Flattening runs after every `Once` hook and before any `Rule` listener, wherever
the plugin is listed, and runs again if a later plugin adds nesting. Unlike
postcss-nested, a JS `Rule` listener listed before it also sees flattened rules.

A subset compared against `postcss-nested` 8.0.1: Sass-style descendant and `&`
selectors, selector lists, deeper nesting, declaration order, and bubbling
`media`, `supports`, `container`, `layer`, `starting-style`. Multiple `&` in a
child use the same selected parent, matching postcss-nested. Attribute/string
ampersands are preserved. No options.

`document`, `font-face` and `keyframes` rules move out of their parent rule.
Statement at-rules such as `@layer a, b;` stay where they are. `@at-root` inside
a rule is an error. Custom bubble/unwrap options and full Sass
semantics are not implemented. Generated formatting may differ from upstream;
fixtures compare selector lists, declarations, conditions and order. Original
source locations are retained for output maps. It is not a CSS-standard
`postcss-nesting` implementation.

### `@postcss-go/import`

A filesystem subset compared against `postcss-import` 16.1.1. Resolves local
paths, optional `.css`, `node_modules` package `style`, a `main` ending in
`.css`, then `index.css`. Paths are canonicalized; cycles produce an error. A
file is included once per condition chain (anonymous layers are never merged),
and expansion is capped at 10000 files. Each file emits one dependency message.
Each call reads current files; there is no cross-task cache to become stale.

Layer/supports/media conditions are preserved, with media outermost. Imported
sources and previous maps are parsed with their own filenames. Remote URLs
remain as imports and are moved ahead of inlined rules; inherited conditions are
appended to them, and combinations that cannot be written on one `@import` are
errors. One `@charset` is kept at the top; conflicting charsets are errors.
Imports that follow other rules are left in place with a warning. No options.
Differences: relative `url()` values are not rewritten, identical content in
different files is not deduplicated, and there is no JS resolver callback,
package exports map or escaped import filename support. Browser hosts reject
this plugin; they do not attempt to emulate a filesystem.

## Implementation boundaries

- Most shipped native plugins use whole-tree `Once`/`OnceExit` hooks. Their
  legacy struct edits are reconciled at that hook boundary.
  `@postcss-go/nested` flattens on a tracked `Root` hook so later `Rule`
  listeners see expanded selectors. Tracked per-node hooks use a dirty
  journal; they do not snapshot the entire tree per callback.
- `pkg/csssyntax` provides lossless tokens, balanced groups, byte positions,
  selector-list splitting and parent-selector expansion. It is a foundation,
  not a full replacement for selector/value semantic parser libraries.
- Go messages are portable records; arbitrary JS result objects are not shared
  with native plugin instances. Standard messages are carried between stages.
- The six-platform CLI workflow cross-compiles Linux/macOS/Windows on
  amd64/arm64. Configuring that matrix does not mean all those binaries have
  been executed or published. Existing addon release workflows still apply.

## Validation and benchmarks

Relevant new tests:

- `pkg/api/tracked_test.go`: tracked revisits, same-value writes, filtered
  listeners, cancellation and insert/delete/replace differential corpus.
- `internal/asthandle/native_plugins_test.go`: dirty journal, newly interned
  children, clone isolation and session cleanup.
- `packages/postcss-go/test/native-pipeline.test.ts`: mixed ordering, retained
  identity, async JS, preflight validation, no retry, mixed permutation corpus
  and boundary/snapshot diagnostics (including CSS-only zero-JS proof).
- `packages/postcss-go/test/native-extensions.test.ts`: fixed-version nesting
  and conditional import comparison, broader nested/import fixtures,
  dependency/maps, message ordering and syntax errors.
- `pkg/csssyntax/syntax_test.go`: lossless foundation corpus for tokens, list
  split and nesting (not a full semantic selector/value parser).
- WASM integration tests and the three loader suites cover their new entries.

Run `pnpm check:all` for the repository gate. It includes a network-dependent
upstream snapshot check. A failed download does not prove snapshot equality.

`node benchmark/native-pipeline.mjs` compares upstream JS, Go with JS plugins,
native, staged and compat on identical CSS. Each mode runs in a fresh process
and verifies exact output. It reports cold time, warm p50/p95, CPU, process
peak RSS and cold-result boundary/snapshot counters. The JS plugins in this
fixture are explicitly equivalent only for that fixture; this is not a broad
ecosystem or performance claim. A repeated noise baseline and 5% regression
gate remain unqualified.

Latest gate results and the measured sample: [validation record](native-plugin-validation.md).
