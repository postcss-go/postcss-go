# @postcss-go/core

## 0.0.7

### Patch Changes

- eb86658: Prepare the 0.0.7 release.

  - Move Node and WASM processing onto the Go-owned AST handle path.
  - Add opt-in native, staged, and compat pipelines with built-in Go plugins
    for discard-comments, discard-empty, nested, and import.
  - Let the webpack, rspack, and vite integrations run those pipelines.
  - Preserve free semicolon formatting across statements.

## 0.0.6

## 0.0.5

### Minor Changes

- Publish the public Go library at `github.com/postcss-go/postcss-go/pkg/api`.
  Install with `go get github.com/postcss-go/postcss-go/pkg/api@v0.0.5`.

### Patch Changes

- dc24a6d: Build vite-loader and webpack-loader during release so published tarballs include `dist/`.

## 0.0.4

## 0.0.3

### Patch Changes

- 889ee70: Fix AST compatibility bugs that broke real-world plugins and Windows source map handling:

  - Keep internal AST fields out of `Object.keys()` results so plugins such as Autoprefixer can enumerate node properties safely.
  - Move proxied nodes correctly in `insertAfter`/`insertBefore`, fixing `postcss-nested` when a rule contains multiple `&` blocks.
  - Normalize backslash `SourceMapURL` values on Windows before parsing previous source maps.

## 0.0.2

### Patch Changes

- cb43b81: Add a dedicated Webpack 5 loader that calls `@postcss-go/core` directly without
  depending on the official `postcss` or `postcss-loader` packages. Document it as
  the supported Webpack integration and remove the `postcss-loader` compatibility
  path from `@postcss-go/core`.

## 0.0.1

### Patch Changes

- fcd0b8b: Initial 0.0.1 release of the Go-backed PostCSS engine: Node.js API, CLI, WASM browser entry, and native addons for macOS, Linux glibc, and Windows.
