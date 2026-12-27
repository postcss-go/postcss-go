# postcss-go

[![CI](https://github.com/postcss-go/postcss-go/actions/workflows/ci.yml/badge.svg)](https://github.com/postcss-go/postcss-go/actions/workflows/ci.yml)
[![npm version](https://img.shields.io/npm/v/@postcss-go/core.svg)](https://www.npmjs.com/package/@postcss-go/core)
[![npm downloads](https://img.shields.io/npm/dm/@postcss-go/core.svg)](https://www.npmjs.com/package/@postcss-go/core)
[![codecov](https://codecov.io/gh/postcss-go/postcss-go/graph/badge.svg)](https://codecov.io/gh/postcss-go/postcss-go)
[![CodSpeed](https://img.shields.io/endpoint?url=https://codspeed.io/badge.json)](https://codspeed.io/postcss-go/postcss-go)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

> **Experimental:** `postcss-go` is not production-ready. APIs and behavior may change.

## Overview

`postcss-go` is a Go port of the core [PostCSS](https://github.com/postcss/postcss) architecture. It provides CSS parsing, AST transformation, processing, stringifying, and source map support, with a public Go library and Node.js packages for runtime integration.

## Goals

- Be faster than PostCSS for common parse, transform, and stringify workloads.
- Stay compatible with the existing PostCSS ecosystem, including plugins and surrounding tooling.

## Packages

| Package                                    | Path                      | Version                                                                                                                                 |
| ------------------------------------------ | ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `github.com/postcss-go/postcss-go/pkg/api` | `pkg/api`                 |                                                                                                                                         |
| `@postcss-go/core`                         | `packages/postcss-go`     | [![npm version](https://img.shields.io/npm/v/@postcss-go/core.svg)](https://www.npmjs.com/package/@postcss-go/core)                     |
| `@postcss-go/webpack-loader`               | `packages/webpack-loader` | [![npm version](https://img.shields.io/npm/v/@postcss-go/webpack-loader.svg)](https://www.npmjs.com/package/@postcss-go/webpack-loader) |
| `@postcss-go/rspack-loader`                | `packages/rspack-loader`  | [![npm version](https://img.shields.io/npm/v/@postcss-go/rspack-loader.svg)](https://www.npmjs.com/package/@postcss-go/rspack-loader)   |
| `@postcss-go/vite-loader`                  | `packages/vite-loader`    | [![npm version](https://img.shields.io/npm/v/@postcss-go/vite-loader.svg)](https://www.npmjs.com/package/@postcss-go/vite-loader)       |

## Documentation

- [Website](https://postcss-go.github.io/)
- [Go API](docs/go-api.md)
- [Architecture](docs/architecture.md)
- [Native plugin specification (draft, Chinese)](docs/native-plugin-spec.md)
- [Native plugins, pipelines and standalone CLI](docs/native-plugins.md)
- [Contributing](docs/contributing.md)

## License

[MIT](LICENSE)

## Acknowledgements

`postcss-go` is an independent Go port of [PostCSS](https://github.com/postcss/postcss) by [Andrey Sitnik](https://github.com/ai), and is not affiliated with or endorsed by the PostCSS project.

Related projects:

- [postcss-cli](https://github.com/postcss/postcss-cli)
- [postcss-load-config](https://github.com/postcss/postcss-load-config)
- [postcss-reporter](https://github.com/postcss/postcss-reporter)
