import { describe, expect, test } from 'vitest';
import { SourceMapConsumer } from 'source-map-js';

import { CssSyntaxError } from '../src/errors.ts';
import { isNativeBridgeAvailable } from '../src/native.ts';
import {
  NativeExecutionError,
  nativePlugin,
  processNative,
  processNativeSync,
  processPipeline,
} from '../src/native-plugins.ts';

test('nativePlugin rejects unbranded objects and non-JSON options', () => {
  const spec = nativePlugin('@postcss-go/discard-empty');
  expect(spec.kind).toBe('native');
  expect(() =>
    processNativeSync('a{}', {
      plugins: [{ kind: 'native', name: '@postcss-go/discard-empty' } as never],
    }),
  ).toThrow(NativeExecutionError);

  expect(() =>
    nativePlugin('@postcss-go/discard-comments', { remove: (() => true) as never }),
  ).toThrow(NativeExecutionError);
  expect(() => nativePlugin('@postcss-go/discard-comments', { value: Number.NaN })).toThrow(
    /finite number/,
  );
  expect(() => nativePlugin('', {})).toThrow(/name is required/);
  expect(() => nativePlugin('demo', {}, '')).toThrow(/non-empty string/);
  expect(() => nativePlugin('demo', { value: 1n as never })).toThrow(/not a JSON value/);
  expect(() => nativePlugin('demo', { value: Symbol('x') as never })).toThrow(/not a JSON value/);
  expect(() =>
    nativePlugin('demo', Object.defineProperty({}, 'value', { get: () => 1 }) as never),
  ).toThrow(/must not be an accessor/);
  expect(() => nativePlugin('demo', { [Symbol('key')]: true } as never)).toThrow(/symbol key/);
});

test('processPipeline rejects unknown modes', async () => {
  await expect(processPipeline('a{}', { mode: 'unknown' } as never)).rejects.toMatchObject({
    code: 'UNSUPPORTED_EXECUTION_MODE',
  });
  await expect(processPipeline('a{}', undefined as never)).rejects.toMatchObject({
    code: 'INVALID_PLUGIN_OPTIONS',
  });
  await expect(processPipeline('a{}', { mode: 'compat' } as never)).rejects.toMatchObject({
    code: 'INVALID_PLUGIN_OPTIONS',
  });
  await expect(
    processPipeline('a{}', { mode: 'staged', stages: null } as never),
  ).rejects.toMatchObject({ code: 'INVALID_PLUGIN_OPTIONS' });
  await expect(
    processPipeline('a{}', {
      mode: 'staged',
      stages: [{ kind: 'js' }],
    } as never),
  ).rejects.toMatchObject({ code: 'INVALID_PLUGIN_OPTIONS' });
  await expect(
    processPipeline('a{}', {
      mode: 'staged',
      stages: [{ kind: 'other', plugins: [] }],
    } as never),
  ).rejects.toMatchObject({ code: 'INVALID_PLUGIN_OPTIONS' });
  await expect(
    processPipeline('a{}', {
      mode: 'staged',
      stages: [{ kind: 'js', plugins: [nativePlugin('@postcss-go/discard-empty')] }],
    }),
  ).rejects.toMatchObject({ code: 'INVALID_PLUGIN_OPTIONS' });
  await expect(
    processPipeline('a{}', {
      mode: 'staged',
      stages: [{ kind: 'native', plugins: [{ postcssPlugin: 'js-only' }] }],
    } as never),
  ).rejects.toMatchObject({ code: 'INVALID_PLUGIN_OPTIONS' });
});

test('native descriptors snapshot JSON and distinguish sharing from cycles', () => {
  const shared = { enabled: true };
  const spec = nativePlugin('demo', { first: shared, second: shared });
  shared.enabled = false;
  expect(spec.options).toEqual({ first: { enabled: true }, second: { enabled: true } });
  expect(Object.isFrozen(spec.options?.first)).toBe(true);
  const cycle: Record<string, unknown> = {};
  cycle.self = cycle;
  expect(() => nativePlugin('demo', cycle as never)).toThrow(/circular/);
  for (const invalid of [
    null,
    [],
    new Date(),
    new Map(),
    { value: undefined },
    { value: new Array(1) },
  ]) {
    expect(() => nativePlugin('demo', invalid as never)).toThrow(NativeExecutionError);
  }
  const keyed = JSON.parse('{"__proto__":{"polluted":true}}');
  expect(JSON.stringify(nativePlugin('demo', keyed).options)).toBe(JSON.stringify(keyed));
  expect(nativePlugin('demo', { nested: [true, null, 1] }, '1.0.0')).toMatchObject({
    version: '1.0.0',
    options: { nested: [true, null, 1] },
  });
});

test('native input validation rejects unsupported syntax and malformed configuration', () => {
  expect(() => nativePlugin('demo', {}, 1 as never)).toThrow(NativeExecutionError);
  expect(() => processNativeSync('a{}', {} as never)).toThrow(NativeExecutionError);
  expect(() => processNativeSync('a{}', { plugins: [], parser: () => {} } as never)).toThrow(
    /Custom parser/,
  );
  expect(() =>
    processNativeSync('a{}', {
      plugins: [nativePlugin('@postcss-go/discard-empty')],
      map: { annotation: () => true },
    } as never),
  ).toThrow(/map callbacks/);
});

describe('processNative addon', () => {
  test.skipIf(!isNativeBridgeAvailable())(
    'maps surviving nodes and isolates concurrent plugin state',
    async () => {
      const options = {
        plugins: [nativePlugin('@postcss-go/discard-comments', { removeAllButFirst: true })],
        from: '/fixtures/input.css',
        to: '/fixtures/output.css',
        map: { inline: false, annotation: false },
      };
      const inputs = ['one', 'two', 'three'].map(
        (name) => `/*! ${name} */\n/* drop */\na { color: red }\n/*! later */`,
      );
      const outputs = await Promise.all(inputs.map((css) => processNative(css, options)));
      for (let index = 0; index < inputs.length; index++) {
        const output = outputs[index];
        expect(output.css).toContain(['one', 'two', 'three'][index]);
        expect(output.css).not.toContain('later');
        expect(output.css).not.toContain('drop');
        const offset = output.css.indexOf('color');
        const before = output.css.slice(0, offset).split('\n');
        const map = new SourceMapConsumer(JSON.parse(output.map!));
        const original = map.originalPositionFor({
          line: before.length,
          column: before.at(-1)!.length,
        });
        expect(original.source).toContain('input.css');
        expect(original.line).toBe(3);
        expect(map.sourceContentFor(original.source!)).toBe(inputs[index]);
      }
    },
  );
  test.skipIf(!isNativeBridgeAvailable())('runs the P1 chain without a JS root', async () => {
    const options = {
      plugins: [
        nativePlugin('@postcss-go/discard-comments', {}, '0.1.0'),
        nativePlugin('@postcss-go/discard-empty'),
      ],
      from: 'in.css',
    };
    const css = '/*! keep */\n/* drop */\na { color: red; }\nb { }\n';
    const sync = processNativeSync(css, options);
    const asyncResult = await processNative(css, options);
    expect(sync.css).toBe(asyncResult.css);
    expect(sync).not.toHaveProperty('root');
    expect(sync.diagnostics).toEqual({
      mode: 'native',
      plugins: ['@postcss-go/discard-comments', '@postcss-go/discard-empty'],
      visits: 0,
      boundaryCalls: 0,
      snapshotReads: 0,
      snapshotBytes: 0,
      jsWrappers: 0,
      jsCallbacks: 0,
    });
    expect(sync.css).toContain('keep');
    expect(sync.css).not.toContain('drop');
    expect(sync.css).not.toContain('b {');
    expect(sync.css).toContain('color');
  });

  test.skipIf(!isNativeBridgeAvailable())(
    'rejects unknown plugins before a successful result',
    () => {
      expect(() => processNativeSync('a{}', { plugins: [nativePlugin('missing-plugin')] })).toThrow(
        NativeExecutionError,
      );
      try {
        processNativeSync('a{}', { plugins: [nativePlugin('missing-plugin')] });
      } catch (error) {
        expect(error).toBeInstanceOf(NativeExecutionError);
        expect((error as NativeExecutionError).code).toBe('UNKNOWN_NATIVE_PLUGIN');
      }
    },
  );

  test.skipIf(!isNativeBridgeAvailable())(
    'keeps CSS syntax errors distinct from plugin errors',
    async () => {
      expect(() =>
        processNativeSync('a {', { plugins: [nativePlugin('@postcss-go/discard-empty')] }),
      ).toThrow(CssSyntaxError);
      await expect(
        processNative('a {', { plugins: [nativePlugin('@postcss-go/discard-empty')] }),
      ).rejects.toBeInstanceOf(CssSyntaxError);
    },
  );
});
