import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';

import { afterEach, beforeEach, expect, test } from 'vitest';

import { CssSyntaxError, nativePlugin, processPipeline } from '../src/index.js';
import { createGoEngine, processWithGoEngine } from '../src/engine.js';

let dir: string;
beforeEach(async () => {
  dir = await fs.realpath(await fs.mkdtemp(path.join(os.tmpdir(), 'pcgo-pipeline-')));
});
afterEach(async () => {
  await fs.rm(dir, { recursive: true, force: true });
});

const imports = () => nativePlugin('@postcss-go/import');

test('JS plugins see the imported file on imported nodes', async () => {
  const dep = path.join(dir, 'dep.css');
  const main = path.join(dir, 'in.css');
  await fs.writeFile(dep, '\n\n.dep { color: red }');
  const seen: Array<{ file?: string; message: string }> = [];
  const output = await processPipeline('@import "./dep.css";\n.main { color: blue }', {
    mode: 'compat',
    from: main,
    plugins: [
      imports(),
      {
        postcssPlugin: 'inspect',
        Declaration(decl, { result }) {
          seen.push({ file: decl.source?.input.file, message: decl.error('x').message });
          decl.warn(result, 'w');
        },
      },
    ],
  });
  expect(seen.map((entry) => entry.file)).toEqual([dep, main]);
  expect(seen[0].message).toContain(`${dep}:3:8`);
  expect(output.messages.filter((m) => m.type === 'warning').map((m) => m.file)).toEqual([
    dep,
    main,
  ]);
});

test('a syntax error in an imported file stays a CssSyntaxError', async () => {
  await fs.writeFile(path.join(dir, 'bad.css'), 'a{');
  for (const mode of ['compat', 'native'] as const) {
    const error = await processPipeline('@import "./bad.css";', {
      mode,
      from: path.join(dir, 'in.css'),
      plugins: [imports()],
    }).catch((cause: unknown) => cause);
    expect(error, mode).toBeInstanceOf(CssSyntaxError);
    expect((error as CssSyntaxError).file, mode).toBe(path.join(dir, 'bad.css'));
  }
});

test('custom syntax options are rejected instead of ignored with a pipeline', async () => {
  const engine = createGoEngine();
  try {
    await expect(
      processWithGoEngine(
        engine,
        {
          options: {},
          plugins: [],
          pipeline: { mode: 'native', plugins: [nativePlugin('@postcss-go/discard-empty')] },
        },
        'a{}',
        { from: path.join(dir, 'in.css'), parser: {} } as never,
      ),
    ).rejects.toThrow('Custom parser options');
  } finally {
    await engine.close();
  }
});

test('later JS rule visitors see the same selectors as with postcss-nested', async () => {
  for (const mode of ['native', 'compat', 'staged'] as const) {
    const nested = nativePlugin('@postcss-go/nested');
    const prefix = {
      postcssPlugin: 'prefix',
      Rule(rule: { selector: string }) {
        if (!rule.selector.startsWith('.p ')) rule.selector = `.p ${rule.selector}`;
      },
    };
    const output = await processPipeline(
      'a{ b{color:red} }',
      mode === 'native'
        ? { mode, plugins: [nested] }
        : mode === 'compat'
          ? { mode, plugins: [nested, prefix] }
          : {
              mode,
              stages: [
                { kind: 'native', plugins: [nested] },
                { kind: 'js', plugins: [prefix] },
              ],
            },
    );
    expect(output.css.replace(/\s+/g, ''), mode).toContain(
      mode === 'native' ? 'ab{color:red}' : '.pab{color:red}',
    );
    expect(output.css, mode).not.toContain('.p b');
  }
});

test('nesting added by a later JS plugin is still flattened in compat mode', async () => {
  const output = await processPipeline('a{color:red}', {
    mode: 'compat',
    plugins: [
      nativePlugin('@postcss-go/nested'),
      {
        postcssPlugin: 'add',
        Declaration(decl, { Rule }) {
          if (decl.prop !== 'color' || decl.value !== 'red') return;
          decl.value = 'blue';
          const child = new Rule({ selector: 'b' });
          child.append({ prop: 'x', value: '1' });
          decl.parent?.append(child);
        },
      },
    ],
  });
  expect(output.css.replace(/\s+/g, '')).toContain('ab{x:1');
});

test('native warnings are Warning instances inside JS plugins', async () => {
  await fs.writeFile(path.join(dir, 'a.css'), '.a{}');
  const texts: string[] = [];
  await processPipeline('.x{} @import "./a.css";', {
    mode: 'compat',
    from: path.join(dir, 'in.css'),
    plugins: [
      imports(),
      {
        postcssPlugin: 'read',
        OnceExit(_root, { result }) {
          texts.push(...result.messages.filter((m) => m.type === 'warning').map(String));
        },
      },
    ],
  });
  expect(texts).toEqual([expect.stringContaining('@postcss-go/import: @import must precede')]);
});

test('session pipelines accept a map annotation callback', async () => {
  const output = await processPipeline('a{}', {
    mode: 'compat',
    from: path.join(dir, 'in.css'),
    to: path.join(dir, 'out.css'),
    map: { inline: false, annotation: () => 'custom.map' },
    plugins: [nativePlugin('@postcss-go/discard-comments')],
  });
  expect(output.css).toContain('sourceMappingURL=custom.map');
});

test('JS plugins read values rewritten by a native plugin', async () => {
  const seen: string[] = [];
  const output = await processPipeline('a{margin: 1px /* c */ 2px}', {
    mode: 'compat',
    plugins: [
      nativePlugin('@postcss-go/discard-comments'),
      {
        postcssPlugin: 'read',
        OnceExit(root) {
          root.walkDecls((decl) => {
            seen.push(decl.value);
          });
        },
      },
    ],
  });
  expect(seen).toEqual(['1px 2px']);
  expect(output.css).toContain('margin: 1px 2px');
});
