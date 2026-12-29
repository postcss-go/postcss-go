# @postcss-go/vite-loader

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

- 55ede10: Add the Vite adapter with configuration loading, source maps, warnings, watched
  dependencies, emitted assets, and syntax-error locations.
  - @postcss-go/core@0.0.4
