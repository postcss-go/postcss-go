import { expect, test } from 'vitest';
import { nativePlugin, processPipeline } from '../src/native-plugins.ts';
import type { Rule } from '../src/ast.ts';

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
