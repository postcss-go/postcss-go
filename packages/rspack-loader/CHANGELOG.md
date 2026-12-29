# @postcss-go/rspack-loader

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

- 928bb73: Add `@postcss-go/rspack-loader`, a dedicated Rspack loader that calls
  `@postcss-go/core` directly without depending on `postcss` or `postcss-loader`.
  - @postcss-go/core@0.0.6

## 0.0.5

### Patch Changes

- Add a dedicated Rspack loader that calls `@postcss-go/core` directly without
  depending on the official `postcss` or `postcss-loader` packages.
