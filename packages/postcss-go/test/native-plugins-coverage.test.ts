import { afterEach, expect, test, vi } from 'vitest';

import { HANDLE_STATUS_PARSE } from '../src/generated/handle-protocol.ts';
import { HandleSession } from '../src/handle-session.ts';
import { SessionOwner } from '../src/handle-facade.ts';
import { isNativeBridgeAvailable } from '../src/native.ts';
import {
  nativePlugin,
  processNative,
  processNativeSync,
  processPipeline,
} from '../src/native-plugins.ts';

afterEach(() => {
  vi.restoreAllMocks();
  vi.doUnmock('../src/native.ts');
});

test.skipIf(!isNativeBridgeAvailable())(
  'compat pipelines remap warnings and invoke filtered native listeners',
  async () => {
    const originalQuery = HandleSession.prototype.query;
    HandleSession.prototype.query = function (handle, kind, options = {}) {
      if (
        kind === 'nativePlugin' &&
        options.action === 'invoke' &&
        options.event === 'Declaration:color'
      ) {
        return { changed: [], messages: [] } as never;
      }
      const result = originalQuery.call(this, handle, kind, options);
      if (
        kind === 'nativePlugin' &&
        options.action === 'prepare' &&
        result &&
        typeof result === 'object'
      ) {
        const prepared = result as { events?: string[] };
        prepared.events = [...(prepared.events ?? []), 'Declaration:color'];
      }
      return result;
    };

    try {
      const output = await processPipeline('@media screen { a { color: red } }\n', {
        mode: 'compat',
        from: 'input.css',
        plugins: [
          nativePlugin('@postcss-go/discard-empty'),
          {
            postcssPlugin: 'warn-from-node',
            Declaration(decl, { result }) {
              decl.warn(result, 'checked');
            },
          },
        ],
      });
      expect(output.css).toContain('color');
      expect(output.messages).toEqual(
        expect.arrayContaining([expect.objectContaining({ type: 'warning', text: 'checked' })]),
      );
      expect(String(output.messages.find((message) => message.text === 'checked')?.file)).toContain(
        'input.css',
      );
    } finally {
      HandleSession.prototype.query = originalQuery;
    }
  },
);

test.skipIf(!isNativeBridgeAvailable())(
  'pipeline parse failures rebuild CSS syntax errors from handle status',
  async () => {
    const originalParse = HandleSession.prototype.parse;
    HandleSession.prototype.parse = function () {
      const error = new Error('bad css') as Error & { status: number };
      error.status = HANDLE_STATUS_PARSE;
      throw error;
    };
    try {
      await expect(
        processPipeline('a {', { mode: 'compat', from: 'input.css', plugins: [] }),
      ).rejects.toThrow(/bad css|CssSyntaxError|Unclosed/);
    } finally {
      HandleSession.prototype.parse = originalParse;
    }
  },
);

test.skipIf(!isNativeBridgeAvailable())(
  'native hooks reject foreign nodes and cleanup ignores release failures',
  async () => {
    const originalHandleId = SessionOwner.prototype.handleId;
    SessionOwner.prototype.handleId = () => undefined;
    try {
      await expect(
        processPipeline('a { color: red }', {
          mode: 'compat',
          plugins: [nativePlugin('@postcss-go/discard-empty')],
        }),
      ).rejects.toThrow(/foreign node/);
    } finally {
      SessionOwner.prototype.handleId = originalHandleId;
    }

    const originalQuery = HandleSession.prototype.query;
    HandleSession.prototype.query = function (handle, kind, options = {}) {
      if (kind === 'nativePlugin' && options.action === 'release') {
        throw new Error('release failed');
      }
      return originalQuery.call(this, handle, kind, options);
    };
    try {
      const output = await processPipeline('a { color: red }', {
        mode: 'compat',
        plugins: [nativePlugin('@postcss-go/discard-empty')],
      });
      expect(output.css).toContain('color');
    } finally {
      HandleSession.prototype.query = originalQuery;
    }
  },
);

test.skipIf(!isNativeBridgeAvailable())(
  'compat pipelines require the native plugin handle capability',
  async () => {
    vi.resetModules();
    vi.doMock('../src/native.ts', async (importOriginal) => {
      const actual = await importOriginal<typeof import('../src/native.ts')>();
      return {
        ...actual,
        createNativeService() {
          const service = actual.createNativeService();
          const bridge = service.handleBridge;
          if (!bridge) return service;
          return {
            handleBridge: new Proxy(bridge, {
              get(target, prop, receiver) {
                if (prop === 'handleProtocolInfo') {
                  return () => {
                    const info = target.handleProtocolInfo();
                    return { ...info, capabilities: new Uint32Array([0]) };
                  };
                }
                const value = Reflect.get(target, prop, receiver);
                return typeof value === 'function' ? value.bind(target) : value;
              },
            }),
            parseSync: service.parseSync.bind(service),
          };
        },
      };
    });
    const { processPipeline: processWithMock } = await import('../src/native-plugins.ts');
    await expect(
      processWithMock('a{}', {
        mode: 'compat',
        plugins: [nativePlugin('@postcss-go/discard-empty')],
      }),
    ).rejects.toMatchObject({ code: 'UNSUPPORTED_CAPABILITY' });
  },
);

test('native bulk decoding rejects missing or mismatched diagnostics', async () => {
  vi.resetModules();
  vi.doMock('../src/native.ts', async (importOriginal) => {
    const actual = await importOriginal<typeof import('../src/native.ts')>();
    return {
      ...actual,
      runBulkProcess: vi.fn(),
      runBulkProcessSync: vi.fn(),
    };
  });
  const native = await import('../src/native.ts');
  const plugins = await import('../src/native-plugins.ts');
  const spec = plugins.nativePlugin('@postcss-go/discard-empty');

  vi.mocked(native.runBulkProcessSync).mockReturnValue(JSON.stringify({ css: 'a{}' }));
  expect(() => plugins.processNativeSync('a{}', { plugins: [spec] })).toThrow(
    /does not support native plugins/,
  );

  vi.mocked(native.runBulkProcessSync).mockReturnValue(
    JSON.stringify({
      css: 'a{}',
      diagnostics: { mode: 'native', plugins: ['other'] },
    }),
  );
  expect(() => plugins.processNativeSync('a{}', { plugins: [spec] })).toThrow(
    /different plugin plan/,
  );

  vi.mocked(native.runBulkProcessSync).mockReturnValue(
    JSON.stringify({
      css: 'a{}',
      diagnostics: { mode: 'native' },
    }),
  );
  expect(plugins.processNativeSync('a{}', { plugins: [] }).css).toBe('a{}');

  vi.mocked(native.runBulkProcess).mockResolvedValue(
    JSON.stringify({
      css: 'a{}',
      diagnostics: { mode: 'compat', plugins: ['@postcss-go/discard-empty'] },
    }),
  );
  await expect(plugins.processNative('a{}', { plugins: [spec] })).rejects.toMatchObject({
    code: 'UNSUPPORTED_CAPABILITY',
  });

  vi.mocked(native.runBulkProcessSync).mockImplementation(() => {
    throw new Error('postcss-go:native:{not-json');
  });
  expect(() => plugins.processNativeSync('a{}', { plugins: [spec] })).toThrow(/\{not-json/);
  try {
    plugins.processNativeSync('a{}', { plugins: [spec] });
  } catch (error) {
    expect(error).toMatchObject({
      name: 'NativeExecutionError',
      code: 'PLUGIN_EXECUTION_FAILED',
      message: '{not-json',
    });
  }

  vi.mocked(native.runBulkProcess).mockRejectedValue(
    new Error(
      'postcss-go:native:{"code":"UNKNOWN_NATIVE_PLUGIN","message":"missing","plugin":"gone"}',
    ),
  );
  await expect(plugins.processNative('a{}', { plugins: [spec] })).rejects.toMatchObject({
    code: 'UNKNOWN_NATIVE_PLUGIN',
    plugin: 'gone',
  });

  vi.mocked(native.runBulkProcessSync).mockImplementation(() => {
    throw new Error('postcss-go:native:{}');
  });
  expect(() => plugins.processNativeSync('a{}', { plugins: [spec] })).toThrow();

  vi.mocked(native.runBulkProcessSync).mockImplementation(() => {
    throw new Error(
      'postcss-go:css-syntax:{"name":"CssSyntaxError","reason":"bad","line":1,"column":1}',
    );
  });
  expect(() => plugins.processNativeSync('a {', { plugins: [spec] })).toThrow();

  vi.mocked(native.runBulkProcessSync).mockImplementation(() => {
    throw 'plain failure';
  });
  expect(() => plugins.processNativeSync('a{}', { plugins: [spec] })).toThrow(/plain failure/);
});

test('native bulk syntax decoding keeps a non-Error structured throw', async () => {
  vi.resetModules();
  vi.doMock('../src/native.ts', async (importOriginal) => {
    const actual = await importOriginal<typeof import('../src/native.ts')>();
    return {
      ...actual,
      runBulkProcessSync: vi.fn(() => {
        throw new Error('postcss-go:css-syntax:{"reason":"bad"}');
      }),
      throwStructuredSyntaxError: () => {
        throw 'syntax-string';
      },
    };
  });
  const plugins = await import('../src/native-plugins.ts');
  expect(() =>
    plugins.processNativeSync('a {', {
      plugins: [plugins.nativePlugin('@postcss-go/discard-empty')],
    }),
  ).toThrow(/postcss-go:css-syntax/);
});

test.skipIf(!isNativeBridgeAvailable())(
  'pipelines cover empty stages, unnamed JS plugins, and proxy fallbacks',
  async () => {
    const empty = await processPipeline('a { color: red }', { mode: 'staged', stages: [] });
    expect(empty.css).toContain('color');
    expect(empty.diagnostics.plugins).toEqual([]);

    const unnamed = await processPipeline('a { color: red }', {
      mode: 'compat',
      plugins: [
        (root) => {
          void root;
        },
      ],
    });
    expect(unnamed.diagnostics.plugins).toEqual(['<js>']);

    const { Node: LiveNode } = await import('../src/ast.ts');
    const livePlugins = await import('../src/native-plugins.ts');
    const proxyOf = Object.getOwnPropertyDescriptor(LiveNode.prototype, 'proxyOf');
    Object.defineProperty(LiveNode.prototype, 'proxyOf', {
      configurable: true,
      get() {
        return undefined;
      },
    });
    try {
      const output = await livePlugins.processPipeline('a { color: red }', {
        mode: 'compat',
        plugins: [livePlugins.nativePlugin('@postcss-go/discard-empty')],
      });
      expect(output.css).toContain('color');
    } finally {
      if (proxyOf) Object.defineProperty(LiveNode.prototype, 'proxyOf', proxyOf);
    }

    await expect(
      processPipeline('a { color: red }', {
        mode: 'compat',
        plugins: [
          {
            postcssPlugin: 'boom',
            Once() {
              throw new Error('pipeline boom');
            },
          },
        ],
      }),
    ).rejects.toThrow(/pipeline boom/);
  },
);

test.skipIf(!isNativeBridgeAvailable())(
  'processNative fills omitted bulk messages from a successful addon payload',
  async () => {
    const result = await processNative('a { color: red }', {
      plugins: [nativePlugin('@postcss-go/discard-empty')],
    });
    expect(result.messages).toEqual([]);
    expect(processNativeSync('a { color: red }', { plugins: [] }).css).toContain('color');
  },
);
