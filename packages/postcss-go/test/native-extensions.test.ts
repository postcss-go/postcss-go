import { mkdtempSync, writeFileSync, rmSync, realpathSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import postcss from 'postcss';
import nested from 'postcss-nested';
import imports from 'postcss-import';
import { expect, test } from 'vitest';
import { nativePlugin, processNative, processPipeline } from '../src/native-plugins.js';

// Compare selector/declaration structure and order. Native nesting preserves
// parsed formatting; upstream reformats generated rule boundaries differently.
function structure(css: string): unknown {
  function visit(node: postcss.AnyNode): unknown {
    return [
      node.type,
      node.type === 'rule'
        ? node.selectors
        : node.type === 'atrule'
          ? [node.name, node.params]
          : node.type === 'decl'
            ? [node.prop, node.value, node.important]
            : node.type === 'comment'
              ? node.text
              : '',
      'nodes' in node ? node.nodes?.map(visit) : undefined,
    ];
  }
  return visit(postcss.parse(css));
}

test.each([
  '.a { color:red; &:hover {color:blue} color:green }',
  '.a,.b { .c,.d {color:red} }',
  '.a { @media screen { color:red; &:hover { color:blue } } }',
  '.a { .b { .c { color:red } } }',
  '.a { &[title="&"] { color:red } }',
  '.a,.b { & + & {color:red} }',
])('native nested matches postcss-nested 8.0.1 structure: %s', async (css) => {
  const upstream = await postcss([nested()]).process(css, { from: undefined });
  const native = await processNative(css, { plugins: [nativePlugin('@postcss-go/nested')] });
  expect(structure(native.css)).toEqual(structure(upstream.css));
});

test('native imports preserve conditions, transitive dependencies and input sources', async () => {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), 'native-import-')));
  try {
    writeFileSync(join(dir, 'child.css'), '@import "leaf.css"; .child {color:blue}');
    writeFileSync(join(dir, 'leaf.css'), '.leaf {color:red}');
    const css =
      '@import "child.css" layer(theme) supports(display: grid) screen; .main{color:black}';
    const opts = {
      from: join(dir, 'main.css'),
      to: join(dir, 'out.css'),
      map: { inline: false, annotation: false },
    };
    const upstream = await postcss([imports()]).process(css, opts);
    const result = await processNative(css, {
      ...opts,
      plugins: [nativePlugin('@postcss-go/import')],
    });
    expect(structure(result.css)).toEqual(structure(upstream.css));
    expect(result.messages.map((m) => m.file)).toEqual([
      join(dir, 'child.css'),
      join(dir, 'leaf.css'),
    ]);
    expect(JSON.parse(result.map!).sources).toEqual(
      expect.arrayContaining(['main.css', 'child.css', 'leaf.css']),
    );
    const staged = await processPipeline(css, {
      ...opts,
      mode: 'staged',
      stages: [
        { kind: 'native', plugins: [nativePlugin('@postcss-go/import')] },
        {
          kind: 'js',
          plugins: [
            {
              postcssPlugin: 'observe',
              Once(root) {
                expect(root.nodes[0].type).toBe('atrule');
              },
            },
          ],
        },
      ],
    });
    expect(staged.messages).toEqual(result.messages);
    expect(structure(staged.css)).toEqual(structure(result.css));
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('staged messages remain ordered and map.prev is evaluated once', async () => {
  let calls = 0;
  const result = await processPipeline('.a{color:red}', {
    mode: 'staged',
    from: 'input.css',
    map: {
      inline: false,
      prev: () => {
        calls++;
        return false;
      },
    },
    stages: [
      {
        kind: 'js',
        plugins: [
          {
            postcssPlugin: 'first',
            Once(_root, { result }) {
              result.warn('first');
            },
          },
        ],
      },
      { kind: 'native', plugins: [nativePlugin('@postcss-go/discard-comments')] },
      {
        kind: 'js',
        plugins: [
          {
            postcssPlugin: 'last',
            Once(_root, { result }) {
              result.warn('last');
            },
          },
        ],
      },
    ],
  });
  expect(calls).toBe(1);
  expect(result.messages.map((m) => m.text)).toEqual(['first', 'last']);
});

test('pipeline parse errors retain the CSS syntax error contract', async () => {
  await expect(
    processPipeline('a {', { mode: 'compat', from: 'input.css', plugins: [] }),
  ).rejects.toMatchObject({ name: 'CssSyntaxError', line: 1 });
});
