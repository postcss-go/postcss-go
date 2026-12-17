# Native pipeline validation — 2026-10-01

## Repository gates

`pnpm check:all` completed successfully after this review:

- Generated handle protocol, formatting, ESLint, Go vet and workspace type checks.
- 748 JavaScript tests: core 623, compat 59, webpack 19, rspack 19, Vite 14, shared 14.
- All Go packages, including native CLI, tracked callbacks, journal and messages.
- Upstream and Go-backed upstream suites: 701 tests each, no skips.
- Remote snapshot matches pinned PostCSS commit `e544bffc4f4b3966d8ec69c41744b3ed65afc64a`.
- All workspace builds, native addon and WASM artifacts.

A clean npm tarball installation exercised native sync/async, staged and compat,
plus the exported registry manifest. Real WASM Worker tests cover native P1
execution and filesystem capability rejection. This does not qualify all
browser engines or every binary platform.

The standalone CLI ran with an empty `PATH` and produced expected CSS,
external source map and four-plugin manifest. Cross-compilation succeeded for
Linux, macOS and Windows, each on amd64 and arm64. Only the local macOS arm64
binary was executed. Nothing was published.

## Performance sample

Command: `node benchmark/native-pipeline.mjs` after the repository gates.
Apple M1 Max, macOS arm64; Node 24.21.0; Go 1.26.3. Input: 1,180 bytes,
30 populated rules, empty siblings and comments; maps off. Five warmups and
30 measured iterations per mode, each in a separate process. The script checks
exact CSS equality before and during measurement. Cold-result diagnostics now
also report visits, boundaryCalls, snapshotReads, snapshotBytes, jsWrappers and
jsCallbacks (zeros for CSS-only native).

| Mode       | Cold ms | Warm p50 ms | Warm p95 ms | Peak RSS MiB | Measured-loop CPU ms |
| ---------- | ------: | ----------: | ----------: | -----------: | -------------------: |
| postcss-js |  32.396 |       0.291 |       1.005 |         66.0 |                 23.7 |
| go-js      | 607.786 |      26.138 |      33.169 |        119.8 |                939.5 |
| native     |  21.835 |       0.211 |       0.607 |         68.9 |                  8.7 |
| staged     |  43.380 |      15.990 |      20.787 |        113.5 |                570.3 |
| compat     |  44.979 |      14.198 |      17.312 |        111.0 |                501.5 |

Cold time includes the selected engine's module loading and first processing
call, but not OS process launch. RSS covers the whole process, including Node
and Go; it is not incremental plugin memory. CPU is the total measured loop.
The comparison uses two fixture-specific JS plugins, not the entire upstream
packages' option space. Larger inputs can be selected with
`NATIVE_BENCH_RULES`; iteration count uses `NATIVE_BENCH_ITERATIONS`.

This is a reproducible smoke benchmark with one-shot boundary/snapshot counters,
not an accepted noise baseline or a release speedup claim. An earlier run during
test/build load measured native p50 0.919 ms and upstream p50 0.221 ms,
reversing the ordering of the later sample. Mixed execution remains much slower
than upstream on this fixture. The default JS path is not changed. Profile the
bridge and session work before considering default replacement or the optional
M7 optimizations.

## Newly closed qualification

- Mixed plugin permutation differential corpus for native / staged / compat
  (`packages/postcss-go/test/native-pipeline.test.ts`), plus tracked insert /
  delete / replace / same-value cases (`pkg/api/tracked_test.go`).
- Broader nesting and multi-import fixtures within the documented subset
  (`packages/postcss-go/test/native-extensions.test.ts`); lossless
  selector/value foundation corpus (`pkg/csssyntax/syntax_test.go`).
- Boundary/snapshot counters on pipeline diagnostics and the native CSS-only
  zero-JS proof; benchmark emits the cold-result sample.

## Remaining qualification

- Full selector/value semantic parsing beyond the lossless foundation, and
  still-broader real-project nested/import fixtures outside the namespaced
  subset differences already documented.
- Actual execution of all platform artifacts and browser-engine release smoke
  tests.
- Repeated performance/noise baseline, maps/batch/import workloads, Go
  allocation/GC counters, and a validated 5% regression gate. One-shot
  boundary/snapshot samples do not establish that gate.

These open items mean M2–M6 remain implemented in their documented initial
scope; platform/browser smoke and the noise-gated performance claim are still
unsigned.
