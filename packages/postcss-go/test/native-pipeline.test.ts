import { expect, test } from 'vitest';
import postcss from 'postcss';
import { nativePlugin, processNative, processPipeline } from '../src/native-plugins.ts';
import type { Rule } from '../src/ast.ts';

const fixture = '/* remove */ a { color:red } /* keep? */ b{} c{color:blue}';

function comments() {
  return {
    postcssPlugin: 'fixture-comments',
    OnceExit(root: postcss.Root) {
      root.walkComments((n) => n.remove());
    },
  };
}

function empty() {
  return {
    postcssPlugin: 'fixture-empty',
    OnceExit(root: postcss.Root) {
      root.walkRules((n) => {
        if (!n.nodes?.length) n.remove();
      });
    },
  };
}

function tint() {
  return {
    postcssPlugin: 'fixture-tint',
    OnceExit(root: postcss.Root) {
      root.walkDecls((d) => {
        if (d.prop === 'color' && d.value === 'red') d.value = 'crimson';
      });
    },
  };
}

test('compat shares a lifecycle and keeps native hook ordering', async () => {
  const trace: string[] = [];
  const output = await processPipeline('/* remove */ a { color:red } b{}', {
    mode: 'compat',
    plugins: [
      {
        postcssPlugin: 'before',
        Once() {
          trace.push('once');
        },
        OnceExit(root) {
          trace.push(root.nodes[0].type);
        },
      },
      nativePlugin('@postcss-go/discard-comments'),
      {
        postcssPlugin: 'between',
        OnceExit(root) {
          trace.push(root.nodes[0].type);
        },
      },
      nativePlugin('@postcss-go/discard-empty'),
      {
        postcssPlugin: 'after',
        OnceExit(root) {
          trace.push(String(root.nodes.length));
        },
      },
    ],
  });
  expect(trace).toEqual(['once', 'comment', 'rule', '1']);
  expect(output.css).not.toContain('remove');
  expect(output.css).not.toContain('b{');
});

test('stages reuse wrapper identity across native mutations and asynchronous JS', async () => {
  let retained: Rule;
  const result = await processPipeline('/* drop */ a {color:red} b{}', {
    mode: 'staged',
    stages: [
      {
        kind: 'js',
        plugins: [
          {
            postcssPlugin: 'capture',
            Once(root) {
              retained = root.nodes[1] as Rule;
              retained.custom = 42;
            },
          },
        ],
      },
      {
        kind: 'native',
        plugins: [
          nativePlugin('@postcss-go/discard-comments'),
          nativePlugin('@postcss-go/discard-empty'),
        ],
      },
      {
        kind: 'js',
        plugins: [
          {
            postcssPlugin: 'verify',
            async Once(root) {
              await Promise.resolve();
              expect(root.nodes[0]).toBe(retained);
              expect(retained.custom).toBe(42);
              expect(root.nodes).toHaveLength(1);
              root.walkDecls((d) => {
                d.value = 'blue';
              });
            },
          },
        ],
      },
    ],
  });
  expect(result.css).toContain('blue');
  expect(result.diagnostics?.mode).toBe('staged');
});

test('all native stages validate before JS callbacks and errors are not retried', async () => {
  let calls = 0;
  await expect(
    processPipeline('a{}', {
      mode: 'staged',
      stages: [
        {
          kind: 'js',
          plugins: [
            {
              postcssPlugin: 'side-effect',
              Once() {
                calls++;
              },
            },
          ],
        },
        { kind: 'native', plugins: [nativePlugin('missing')] },
      ],
    }),
  ).rejects.toMatchObject({ code: 'UNKNOWN_NATIVE_PLUGIN' });
  expect(calls).toBe(0);
  await expect(
    processPipeline('a{}', {
      mode: 'compat',
      plugins: [
        {
          postcssPlugin: 'fail',
          async Once() {
            calls++;
            throw new Error('stop');
          },
        },
        nativePlugin('@postcss-go/discard-empty'),
      ],
    }),
  ).rejects.toThrow('stop');
  expect(calls).toBe(1);
});

test.each([
  {
    name: 'native-only both plugins',
    run: () =>
      processNative(fixture, {
        plugins: [
          nativePlugin('@postcss-go/discard-comments'),
          nativePlugin('@postcss-go/discard-empty'),
        ],
      }),
    reference: () => postcss([comments(), empty()]).process(fixture, { from: undefined }),
  },
  {
    name: 'compat js-native-js',
    run: () =>
      processPipeline(fixture, {
        mode: 'compat',
        plugins: [tint(), nativePlugin('@postcss-go/discard-comments'), empty()],
      }),
    reference: () => postcss([tint(), comments(), empty()]).process(fixture, { from: undefined }),
  },
  {
    name: 'compat native-js-native',
    run: () =>
      processPipeline(fixture, {
        mode: 'compat',
        plugins: [
          nativePlugin('@postcss-go/discard-comments'),
          tint(),
          nativePlugin('@postcss-go/discard-empty'),
        ],
      }),
    reference: () => postcss([comments(), tint(), empty()]).process(fixture, { from: undefined }),
  },
  {
    name: 'staged native then js',
    run: () =>
      processPipeline(fixture, {
        mode: 'staged',
        stages: [
          {
            kind: 'native',
            plugins: [
              nativePlugin('@postcss-go/discard-comments'),
              nativePlugin('@postcss-go/discard-empty'),
            ],
          },
          { kind: 'js', plugins: [tint()] },
        ],
      }),
    reference: () => postcss([comments(), empty(), tint()]).process(fixture, { from: undefined }),
  },
  {
    name: 'staged js then native then js',
    run: () =>
      processPipeline(fixture, {
        mode: 'staged',
        stages: [
          { kind: 'js', plugins: [tint()] },
          { kind: 'native', plugins: [nativePlugin('@postcss-go/discard-comments')] },
          { kind: 'js', plugins: [empty()] },
        ],
      }),
    reference: () => postcss([tint(), comments(), empty()]).process(fixture, { from: undefined }),
  },
  {
    name: 'staged native-js-native',
    run: () =>
      processPipeline(fixture, {
        mode: 'staged',
        stages: [
          { kind: 'native', plugins: [nativePlugin('@postcss-go/discard-comments')] },
          { kind: 'js', plugins: [tint()] },
          { kind: 'native', plugins: [nativePlugin('@postcss-go/discard-empty')] },
        ],
      }),
    reference: () => postcss([comments(), tint(), empty()]).process(fixture, { from: undefined }),
  },
])('mixed permutation corpus matches upstream: $name', async ({ run, reference }) => {
  const [actual, expected] = await Promise.all([run(), reference()]);
  expect(actual.css).toBe(expected.css);
});

test('native CSS-only diagnostics prove zero JS AST and snapshot traffic', async () => {
  const result = await processNative(fixture, {
    plugins: [
      nativePlugin('@postcss-go/discard-comments'),
      nativePlugin('@postcss-go/discard-empty'),
    ],
  });
  expect(result.diagnostics).toMatchObject({
    mode: 'native',
    visits: 0,
    boundaryCalls: 0,
    snapshotReads: 0,
    snapshotBytes: 0,
    jsWrappers: 0,
    jsCallbacks: 0,
  });
});

test('compat diagnostics expose boundary and snapshot counters', async () => {
  const result = await processPipeline(fixture, {
    mode: 'compat',
    plugins: [
      tint(),
      nativePlugin('@postcss-go/discard-comments'),
      nativePlugin('@postcss-go/discard-empty'),
    ],
  });
  expect(result.diagnostics?.mode).toBe('compat');
  expect(result.diagnostics!.boundaryCalls!).toBeGreaterThan(0);
  expect(result.diagnostics!.snapshotReads!).toBeGreaterThan(0);
  expect(result.diagnostics!.snapshotBytes!).toBeGreaterThan(0);
  expect(result.diagnostics!.jsWrappers!).toBeGreaterThan(0);
  expect(result.diagnostics!.visits!).toBeGreaterThan(0);
});
