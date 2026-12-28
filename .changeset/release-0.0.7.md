---
'@postcss-go/core': patch
'@postcss-go/webpack-loader': patch
'@postcss-go/rspack-loader': patch
'@postcss-go/vite-loader': patch
---

Prepare the 0.0.7 release.

- Move Node and WASM processing onto the Go-owned AST handle path.
- Add opt-in native, staged, and compat pipelines with built-in Go plugins
  for discard-comments, discard-empty, nested, and import.
- Let the webpack, rspack, and vite integrations run those pipelines.
- Preserve free semicolon formatting across statements.
