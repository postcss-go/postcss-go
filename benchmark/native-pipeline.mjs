// Run after pnpm build. Each mode gets a fresh process; timings include CSS-in
// to CSS-out, and peak RSS includes Node, the addon and Go runtime together.
import { fork } from 'node:child_process';
import { performance } from 'node:perf_hooks';
import { cpus, platform, arch } from 'node:os';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const modes = ['postcss-js', 'go-js', 'native', 'staged', 'compat'];
const count = Number(process.env.NATIVE_BENCH_ITERATIONS ?? 30);
const rules = Number(process.env.NATIVE_BENCH_RULES ?? 30);
const input = Array.from(
  { length: rules },
  (_, i) => `/* remove */ .a${i}{color:red} .empty${i}{}\n`,
).join('');
function comments() {
  return {
    postcssPlugin: 'fixture-comments',
    OnceExit(root) {
      root.walkComments((n) => n.remove());
    },
  };
}
function empty() {
  return {
    postcssPlugin: 'fixture-empty',
    OnceExit(root) {
      root.walkRules((n) => {
        if (!n.nodes.length) n.remove();
      });
    },
  };
}

if (process.argv[2] === '--child') {
  const mode = process.argv[3];
  const start = performance.now();
  let upstream = mode === 'postcss-js' ? (await import('postcss')).default : undefined;
  const core =
    mode === 'postcss-js' ? undefined : await import('../packages/postcss-go/dist/index.js');
  const plugins = core
    ? [
        core.nativePlugin('@postcss-go/discard-comments', { removeAll: true }),
        core.nativePlugin('@postcss-go/discard-empty'),
      ]
    : [];
  const options = { from: 'fixture.css', map: false };
  const run = () =>
    mode === 'postcss-js'
      ? upstream([comments(), empty()]).process(input, options)
      : mode === 'go-js'
        ? core.default([comments(), empty()]).process(input, options)
        : mode === 'native'
          ? core.processNative(input, { ...options, plugins })
          : mode === 'compat'
            ? core.processPipeline(input, { ...options, mode, plugins: [plugins[0], empty()] })
            : core.processPipeline(input, {
                ...options,
                mode: 'staged',
                stages: [
                  { kind: 'native', plugins: [plugins[0]] },
                  { kind: 'js', plugins: [empty()] },
                ],
              });
  const first = await run();
  const coldMs = performance.now() - start;
  upstream ??= (await import('postcss')).default;
  const expected = (await upstream([comments(), empty()]).process(input, options)).css;
  if (first.css !== expected) throw new Error(`${mode}: output mismatch`);
  for (let i = 0; i < 5; i++) await run();
  const cpu = process.cpuUsage();
  const samples = [];
  for (let i = 0; i < count; i++) {
    const t = performance.now();
    const result = await run();
    samples.push(performance.now() - t);
    if (result.css !== expected) throw new Error('output mismatch');
  }
  samples.sort((a, b) => a - b);
  const diagnostics = first.diagnostics ?? first.nativePlan ?? null;
  process.send({
    mode,
    coldMs,
    p50Ms: samples[Math.floor(count * 0.5)],
    p95Ms: samples[Math.floor(count * 0.95)],
    cpuUs: process.cpuUsage(cpu),
    peakRssKiB: process.resourceUsage().maxRSS,
    iterations: count,
    inputBytes: Buffer.byteLength(input),
    diagnostics: diagnostics
      ? {
          visits: diagnostics.visits ?? 0,
          boundaryCalls: diagnostics.boundaryCalls ?? 0,
          snapshotReads: diagnostics.snapshotReads ?? 0,
          snapshotBytes: diagnostics.snapshotBytes ?? 0,
          jsWrappers: diagnostics.jsWrappers ?? 0,
          jsCallbacks: diagnostics.jsCallbacks ?? diagnostics.visits ?? 0,
        }
      : {
          visits: 0,
          boundaryCalls: 0,
          snapshotReads: 0,
          snapshotBytes: 0,
          jsWrappers: 0,
          jsCallbacks: 0,
        },
  });
  process.exit(0);
} else {
  const results = [];
  for (const mode of modes) {
    results.push(
      await new Promise((resolve, reject) => {
        const child = fork(fileURLToPath(import.meta.url), ['--child', mode], {
          stdio: ['ignore', 'inherit', 'inherit', 'ipc'],
        });
        let result;
        child.on('message', (value) => {
          result = value;
        });
        child.on('error', reject);
        child.on('exit', (code) =>
          code === 0 && result ? resolve(result) : reject(new Error(`${mode}: exit ${code}`)),
        );
      }),
    );
  }
  console.log(
    JSON.stringify(
      {
        node: process.version,
        go: execFileSync('go', ['version'], { encoding: 'utf8' }).trim(),
        platform: platform(),
        arch: arch(),
        cpu: cpus()[0].model,
        fixture: `${rules} rules plus empty siblings and comments; maps off; equivalent fixture-only JS plugins`,
        limitations:
          'Cold includes the selected engine module loading; one run is not a noise baseline. RSS is process peak, not incremental. Boundary/snapshot counters come from one cold result diagnostics sample, not a repeated noise baseline or 5% gate.',
        results,
      },
      null,
      2,
    ),
  );
}
