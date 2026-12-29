# @postcss-go/webpack-loader

## 0.0.7

### Patch Changes

- eb86658: Prepare the 0.0.7 release.

  - Move Node and WASM processing onto the Go-owned AST handle path.
  - Add opt-in native, staged, and compat pipelines with built-in Go plugins
    for discard-comments, discard-empty, nested, and import.
  - Let the webpack, rspack, and vite integrations run those pipelines.
  - Preserve free semicolon formatting across statements.

- Updated dependencies [eb86658]
  - @postcss-go/core@0.0.7

## 0.0.6

### Patch Changes

- @postcss-go/core@0.0.6

## 0.0.5

### Patch Changes

- Updated dependencies [dc24a6d]
  - @postcss-go/core@0.0.5

## 0.0.4

### Patch Changes

- @postcss-go/core@0.0.4

## 0.0.3

### Patch Changes

- Updated dependencies [889ee70]
  - @postcss-go/core@0.0.3

## 0.0.1

### Patch Changes

- cb43b81: Add a dedicated Webpack 5 loader that calls `@postcss-go/core` directly without
  depending on the official `postcss` or `postcss-loader` packages. Document it as
  the supported Webpack integration and remove the `postcss-loader` compatibility
  path from `@postcss-go/core`.
- Updated dependencies [cb43b81]
  - @postcss-go/core@0.0.2
