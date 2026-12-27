# postcss-go

Node.js API and CLI for `postcss-go`.

This package is the primary JS/TS integration point for:

- local Node.js usage
- bundler integrations
- CLI (`postcss-go`)
- native Node-API integration with the Go engine

## Install

```bash
npm i -D @postcss-go/core
```

A compatible `@postcss-go/native-*` platform package is required at runtime.
Missing native artifacts are reported as backend-unavailable errors; there is
no child-process transport fallback.

## Go-native plugins

The CSS-only native API runs compiled Go plugins without constructing a JS AST:

```ts
import { nativePlugin, processNative } from '@postcss-go/core';

const result = await processNative('/* drop */ a { color: red } b {}', {
  plugins: [
    nativePlugin('@postcss-go/discard-comments'),
    nativePlugin('@postcss-go/discard-empty'),
  ],
});
console.log(result.css);
```

`processNativeSync` is the synchronous counterpart. Results contain CSS, optional
maps, messages, and plan diagnostics; they do not contain `root`. Plugin options
are immutable JSON snapshots. Unknown plugins/options and version mismatches
fail before plugin execution. Custom syntax is not accepted by this API.

The builtins are namespaced implementations with documented differences, not
automatic replacements for similarly named npm plugins. JS plugins continue to
use the existing Processor API. `processPipeline` also accepts opt-in `staged` and `compat` modes. Stages
share one Go AST; compat runs native hooks within the JS visitor lifecycle.
See [the execution guide](../../docs/native-plugins.md) for examples and the
supported plugin subsets.

See the [native plugin reference](https://github.com/postcss-go/postcss-go/blob/main/docs/native-plugins.md)
for options, versions, and compatibility limits.

## CLI

```bash
postcss-go input.css -o output.css
postcss-go src/**/*.css --base src --dir build
cat input.css | postcss-go -u autoprefixer > output.css
postcss-go input.css -o output.css --no-map
```

The CLI mirrors [postcss-cli](https://github.com/postcss/postcss-cli) options: glob inputs, `--dir` / `--replace` / `-o`, watch mode, `postcss.config.js`, and `--use` plugin chains.

The CLI always uses the Go engine. JS plugin chains run through the
postcss-go-owned plugin runtime before Go parse/stringify and source-map
generation.

## Webpack

Use the dedicated `@postcss-go/webpack-loader` package. It calls this package
directly and does not depend on `postcss` or the official `postcss-loader`:

```bash
npm i -D @postcss-go/core @postcss-go/webpack-loader css-loader
```

```js
// webpack.config.cjs
const autoprefixer = require('autoprefixer');

module.exports = {
  module: {
    rules: [
      {
        test: /\.css$/i,
        use: [
          'css-loader',
          {
            loader: '@postcss-go/webpack-loader',
            options: {
              sourceMap: true,
              postcssOptions: {
                config: false,
                plugins: [autoprefixer()],
              },
            },
          },
        ],
      },
    ],
  },
};
```

The integration preserves loader source maps (including previous maps from
upstream loaders such as `sass-loader`), warnings, emitted assets,
dependency messages, syntax errors, and PostCSS AST metadata. See the
[`@postcss-go/webpack-loader` documentation](../webpack-loader/README.md) for
its configuration contract.

Custom parsers, syntax implementations, stringifiers, and `LazyResult` are not
supported.

## Rspack

Use the dedicated `@postcss-go/rspack-loader` package. It calls this package
directly and does not depend on `postcss` or the official `postcss-loader`:

```bash
npm i -D @postcss-go/core @postcss-go/rspack-loader @rspack/core
```

```js
// rspack.config.cjs
const autoprefixer = require('autoprefixer');

module.exports = {
  module: {
    rules: [
      {
        test: /\.css$/i,
        use: [
          'css-loader',
          {
            loader: '@postcss-go/rspack-loader',
            options: {
              sourceMap: true,
              postcssOptions: {
                config: false,
                plugins: [autoprefixer()],
              },
            },
          },
        ],
      },
    ],
  },
};
```

See the [`@postcss-go/rspack-loader` documentation](../rspack-loader/README.md) for
its configuration contract. The Webpack and Rspack loaders share the same
processing options, source-map, warning, dependency, and asset behavior.

## Vite

Use the dedicated `@postcss-go/vite-loader` package. It runs before Vite's
built-in CSS pipeline and forwards source maps, warnings, watched dependencies,
and emitted assets:

```bash
npm i -D @postcss-go/core @postcss-go/vite-loader vite
```

```js
// vite.config.js
import postcssGo from '@postcss-go/vite-loader';
import autoprefixer from 'autoprefixer';

export default {
  plugins: [
    postcssGo({
      postcssOptions: {
        config: false,
        plugins: [autoprefixer()],
      },
    }),
  ],
};
```

See the [`@postcss-go/vite-loader` documentation](../vite-loader/README.md) for
configuration lookup, source-map defaults, and supported CSS request types.

## Config

The built-in config loader supports `postcss.config.js`, `.cjs`, `.mjs`, and the
equivalent `.postcssrc.*` names without `postcss-load-config`. JSON config is
also supported when it does not need executable plugins.

```ts
import type { PostcssGoConfigExport } from '@postcss-go/core';

const config: PostcssGoConfigExport = (ctx) => ({
  // Prefer CLI `--map` / `--no-map` when present; otherwise choose by env.
  map: ctx.options.map ?? (ctx.env === 'production' ? { inline: false } : false),
  plugins: {
    autoprefixer: {},
  },
});

export default config;
```

`plugins` accepts an array of plugin instances or an object mapping module IDs
to options (`false` disables an entry and `true` calls the creator without
options). Processing options such as `parser`, `syntax`, `stringifier`, and
`map` may be placed at the top level or under `options`; top-level values win.
Function configs receive a typed `ConfigContext` with `env`, config `cwd`, the
current input's `file` fields, and CLI-derived `options`.

On the CLI, explicit `--map` / `--no-map` override config `map`, and `--use`
replaces only the plugin list while still loading other config options.

Source maps for standard CSS are generated from Go AST locations. Custom
parser, syntax, or stringifier implementations currently throw
`UnsupportedSyntaxError`; the package never falls back to PostCSS.

## Backend reporting

```ts
import postcss, { getBackendCapabilities } from '@postcss-go/core';

const installed = getBackendCapabilities();
console.log(installed.asynchronous?.backend); // "native" or null

const result = await postcss().process('a { color: red }');
console.log(result.backend); // backend used for this operation: "native"
```

## Browser / WASM

For browsers, use the `@postcss-go/core/wasm` entry. It re-exports the browser
API and ships the classic Worker plus WASM assets:

```ts
import { createBrowserProcessor } from '@postcss-go/core/wasm';

const processor = createBrowserProcessor([], {
  // Copy these three package assets to your application's public directory.
  workerUrl: '/postcss-go/worker.js',
  wasmUrl: '/postcss-go/postcss-go.wasm',
  wasmExecUrl: '/postcss-go/wasm_exec.js',
});
```

See the [browser WASM guide](https://postcss-go.github.io/guide/browser-wasm/) for CSP and asset-loading details.
Browser plugins run against a main-thread Go/WASM handle session
(`postcssGoHandles`); the Worker stays string-in/string-out.
`helpers.postcss.parse`, `root.append('.a{}')`, `Node#toString()`, and
`helpers.postcss.stringify` throw `SyncBackendUnavailableError`.

`isNativeBridgeAvailable()` is the boolean discovery shortcut. The CLI prints
`Backend: native (native addon available)` with `--verbose`. There is no silent
child-process, WASM, or PostCSS fallback in Node.

## Compatibility boundary

| Area                                 | Supported                                        | Boundary                                                              |
| ------------------------------------ | ------------------------------------------------ | --------------------------------------------------------------------- |
| Config files                         | JS, MJS, CJS, JSON; object or async function     | No `postcss-load-config` search extensions                            |
| Plugins                              | PostCSS-shaped sync and async plugin lifecycle   | Runs on postcss-go-owned AST classes                                  |
| Parser / syntax / stringifier config | Typed and validated                              | Currently rejected with `UnsupportedSyntaxError`                      |
| Source maps                          | Previous maps, inline/external maps, annotations | Generated and composed by Go                                          |
| Node backend                         | Async worker-backed and explicit sync N-API      | Compatible native package is required                                 |
| LazyResult                           | Not supported                                    | `process()` is an explicit Promise; use `processSync()` for sync work |

## Migrating from PostCSS

1. Install `@postcss-go/core` and remove `postcss`, `postcss-load-config`, and
   `postcss-reporter` if nothing else uses them. For Webpack, replace
   `postcss-loader` with `@postcss-go/webpack-loader` so the `postcss` peer is
   no longer required. For Rspack, use `@postcss-go/rspack-loader` the same way.
   For Vite, add `@postcss-go/vite-loader` to the Vite plugin list.
2. Replace the CLI command with `postcss-go`; keep a supported
   `postcss.config.*` file and plugin list.
3. Replace implicit `LazyResult` reads with `await processor.process(...)`, or
   call `processSync(...)` for an entirely synchronous plugin chain.
4. Remove explicit default parser/stringifier delegates. Audit custom syntax
   and custom AST nodes: postcss-go rejects these boundaries instead of
   falling back to PostCSS.
5. Check `getBackendCapabilities()` during startup when native installation is
   optional in your deployment, and inspect `result.backend` in diagnostics.

## Development

```bash
pnpm --filter @postcss-go/core test
pnpm --filter @postcss-go/core test:cli
pnpm --filter @postcss-go/webpack-loader test
pnpm --filter @postcss-go/rspack-loader test
pnpm --filter @postcss-go/vite-loader test
```
