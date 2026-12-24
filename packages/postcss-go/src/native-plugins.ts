import {
  materializePreviousMap,
  normalizeProcessOptions,
  type NormalizeProcessOptionsInput,
} from '@postcss-go/shared/map-options';
import { joinMapAnnotationPath } from '@postcss-go/shared/map-path';

import { CssSyntaxError } from './errors.js';
import { runBulkProcess, runBulkProcessSync, throwStructuredSyntaxError } from './native.js';
import { assertSupportedSyntax } from './syntax-options.js';
import type { SourcePosition } from './types.js';
import { Warning } from './warning.js';

export * from './native-plugin-spec.js';
import {
  isNativePluginSpec,
  NativeExecutionError,
  type NativePluginSpec,
  type NativeProcessOptions,
  type CssOutput,
  type ProcessingMessage,
} from './native-plugin-spec.js';
const nativeErrorPrefix = 'postcss-go:native:';

/** CSS-only native plugin chain. Does not create a JS AST. */
export async function processNative(
  css: string,
  options: NativeProcessOptions,
): Promise<CssOutput> {
  const payload = encodeNativeRequest(options);
  try {
    return decodeBulkResult(options, await runBulkProcess(css, payload));
  } catch (error) {
    throw normalizeBulkError(css, options, error);
  }
}

/** Synchronous CSS-only native plugin chain. Does not create a JS AST. */
export function processNativeSync(css: string, options: NativeProcessOptions): CssOutput {
  const payload = encodeNativeRequest(options);
  try {
    return decodeBulkResult(options, runBulkProcessSync(css, payload));
  } catch (error) {
    throw normalizeBulkError(css, options, error);
  }
}

export type PipelineOptions = Omit<NativeProcessOptions, 'plugins'> &
  (
    | { mode: 'native'; plugins: readonly NativePluginSpec[] }
    | {
        mode: 'compat';
        plugins: readonly (NativePluginSpec | import('./plugin-types.js').AcceptedPlugin)[];
      }
    | {
        mode: 'staged';
        stages: readonly (
          | { kind: 'native'; plugins: readonly NativePluginSpec[] }
          | { kind: 'js'; plugins: readonly import('./plugin-types.js').AcceptedPlugin[] }
        )[];
      }
  );

/** Run every stage on one Go AST; compat uses one shared visitor lifecycle. */
export async function processPipeline(css: string, options: PipelineOptions): Promise<CssOutput> {
  if (!options)
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'pipeline options are required');
  if (!['native', 'staged', 'compat'].includes(options.mode)) {
    throw new NativeExecutionError(
      'UNSUPPORTED_EXECUTION_MODE',
      'expected native, staged or compat',
    );
  }
  if (options.mode === 'native') return processNative(css, options);
  if (
    options.mode === 'staged' ? !Array.isArray(options.stages) : !Array.isArray(options.plugins)
  ) {
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'expected a plugin or stage array');
  }
  const groups =
    options.mode === 'compat'
      ? [options.plugins]
      : options.stages.map((stage) => {
          if (!stage || !Array.isArray(stage.plugins))
            throw new NativeExecutionError(
              'INVALID_PLUGIN_OPTIONS',
              'stage plugins must be an array',
            );
          if (stage.kind !== 'native' && stage.kind !== 'js')
            throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'invalid stage kind');
          if (stage.kind === 'js' && stage.plugins.some(isNativePluginSpec))
            throw new NativeExecutionError(
              'INVALID_PLUGIN_OPTIONS',
              'JS stages cannot contain native descriptors',
            );
          if (
            stage.kind === 'native' &&
            stage.plugins.some((plugin) => !isNativePluginSpec(plugin))
          )
            throw new NativeExecutionError(
              'INVALID_PLUGIN_OPTIONS',
              'native stage requires nativePlugin descriptors',
            );
          return stage.plugins;
        });
  const specs = groups.flat().filter(isNativePluginSpec);
  // Validate the transport request and syntax before opening the AST session.
  const processOptions = materializePreviousMap(options);
  const { map } = processOptions;
  encodeNativeRequest({
    ...processOptions,
    // The session path runs annotation callbacks in JavaScript.
    map:
      map && typeof map === 'object' && typeof map.annotation === 'function'
        ? { ...map, annotation: false }
        : map,
    plugins: specs,
  });
  const [{ createNativeService }, { SessionOwner }, runtime, { planHandleExecution }, protocol] =
    await Promise.all([
      import('./native.js'),
      import('./handle-facade.js'),
      import('./plugin-runtime.js'),
      import('./handle-plan.js'),
      import('./generated/handle-protocol.js'),
    ]);
  const service = createNativeService();
  const bridge = service.handleBridge;
  if (
    !bridge ||
    !(bridge.handleProtocolInfo().capabilities[0] & protocol.HANDLE_CAPABILITY_NATIVEPLUGINS)
  ) {
    throw new NativeExecutionError(
      'UNSUPPORTED_CAPABILITY',
      'native plugin handle capability is unavailable; rebuild the addon',
    );
  }
  let owner: InstanceType<typeof SessionOwner>;
  try {
    owner = new SessionOwner(bridge, css, {
      from: processOptions.from,
      map: processOptions.map,
      mutableStructure: true,
    });
  } catch (error) {
    if ((error as { status?: number })?.status === protocol.HANDLE_STATUS_PARSE) {
      service.parseSync(css, processOptions);
    }
    throw error;
  }
  const instances: number[] = [];
  try {
    owner.session.query(owner.session.rootHandle, 'nativePlugin', { action: 'validate', specs });
    const normalized = [];
    for (const group of groups) {
      const plugins = group.map((plugin) => {
        if (!isNativePluginSpec(plugin)) return plugin;
        return {
          postcssPlugin: plugin.name,
          prepare(result: import('./plugin-runtime.js').PluginResult) {
            owner.flushPatches();
            owner.recordBoundaryCall();
            const prepared = owner.session.query<{
              id: number;
              events: string[];
              changed?: number[];
              messages?: ProcessingMessage[];
            }>(owner.session.rootHandle, 'nativePlugin', { action: 'prepare', spec: plugin });
            instances.push(prepared.id);
            owner.refreshNative(prepared.changed ?? []);
            result.messages.push(...toResultMessages(prepared.messages));
            const listeners: Record<string, unknown> = {};
            for (const event of prepared.events) {
              const callback = (node: import('./ast.js').Node) => {
                owner.flushPatches();
                const id = owner.handleId(node.proxyOf ?? node);
                if (id === undefined) throw new Error('native hook received a foreign node');
                owner.recordBoundaryCall();
                const output = owner.session.query<{
                  changed?: number[];
                  messages?: ProcessingMessage[];
                }>(id, 'nativePlugin', { action: 'invoke', id: prepared.id, event });
                owner.refreshNative(output.changed ?? []);
                result.messages.push(...toResultMessages(output.messages));
              };
              const split = event.indexOf(':');
              if (split < 0) listeners[event] = callback;
              else {
                const name = event.slice(0, split);
                const group = (listeners[name] ??= {}) as Record<string, unknown>;
                group[event.slice(split + 1)] = callback;
              }
            }
            return listeners;
          },
        };
      });
      normalized.push(await runtime.normalizePlugins(plugins));
    }
    const messages: ProcessingMessage[] = [];
    let result: import('./plugin-runtime.js').PluginResult | undefined;
    if (normalized.length === 0) normalized.push([]);
    for (let index = 0; index < normalized.length; index++) {
      const plugins = normalized[index];
      owner.root.walk((node) => {
        node.markDirty();
      });
      owner.root.markDirty();
      result = await runtime.executeHandleAsync(
        owner,
        planHandleExecution(bridge, Boolean(options.map), plugins),
        plugins,
        css,
        processOptions as import('@postcss-go/shared/map-options').ProcessFileOptions,
        undefined,
        service,
        index === normalized.length - 1,
        messages as import('./plugin-runtime.js').PluginResult['messages'],
      );
      messages.splice(0, messages.length, ...(result.messages as ProcessingMessage[]));
    }
    return {
      css: result!.css,
      map: result!.map?.toString(),
      mapFile: result!.mapFile,
      messages: messages.map((message) => {
        if (message.type !== 'warning') return message;
        const { type, text, plugin, line, column, endLine, endColumn } = message;
        const node = message.node as import('./ast.js').Node | undefined;
        const file = message.file ?? node?.source?.input?.file;
        return { type, text, plugin, file, line, column, endLine, endColumn };
      }),
      diagnostics: {
        mode: options.mode,
        plugins: groups
          .flat()
          .map((p) =>
            isNativePluginSpec(p)
              ? p.name
              : ((p as { postcssPlugin?: string }).postcssPlugin ?? '<js>'),
          ),
        visits: owner.diagnostics.visits,
        boundaryCalls: owner.diagnostics.boundaryCalls,
        snapshotReads: owner.diagnostics.snapshotReads,
        snapshotBytes: owner.diagnostics.snapshotBytes,
        jsWrappers: owner.wrapperCount(),
        jsCallbacks: owner.diagnostics.visits,
      },
    };
  } catch (error) {
    throw normalizeBulkError(css, { ...options, plugins: specs }, error);
  } finally {
    for (const id of instances) {
      try {
        owner.recordBoundaryCall();
        owner.session.query(owner.session.rootHandle, 'nativePlugin', { action: 'release', id });
      } catch {
        /* session cleanup below */
      }
    }
    owner.close();
  }
}

/** JS plugins expect warnings to be Warning instances, not wire records. */
function toResultMessages(messages: ProcessingMessage[] = []): never[] {
  return messages.map((message) => {
    if (message.type !== 'warning') return message;
    const { text, plugin, file, line, column, endLine, endColumn } = message;
    // Wire positions carry no offset; Warning only reads line and column.
    const at = (row: unknown, col: unknown) =>
      row ? ({ line: Number(row), column: Number(col) } as SourcePosition) : undefined;
    return new Warning(String(text ?? ''), {
      plugin: plugin as string | undefined,
      ...(file ? { file } : {}),
      start: at(line, column),
      end: at(endLine, endColumn),
    });
  }) as never[];
}

function encodeNativeRequest(options: NativeProcessOptions): string {
  if (!options || !Array.isArray(options.plugins)) {
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'plugins must be an array', {
      path: 'plugins',
    });
  }
  assertSupportedSyntax(
    options as NativeProcessOptions & { parser?: unknown; syntax?: unknown; stringifier?: unknown },
  );
  const plugins = options.plugins.map((plugin, index) => {
    if (!isNativePluginSpec(plugin)) {
      throw new NativeExecutionError(
        'INVALID_PLUGIN_OPTIONS',
        'processNative only accepts specs created by nativePlugin()',
        { path: `plugins[${index}]` },
      );
    }
    return {
      kind: 'native' as const,
      name: plugin.name,
      ...(plugin.version === undefined ? {} : { version: plugin.version }),
      ...(plugin.options === undefined ? {} : { options: plugin.options }),
    };
  });
  rejectMapCallback(options.map);
  const normalized = normalizeProcessOptions(
    materializePreviousMap({
      from: options.from,
      to: options.to,
      map: options.map,
    }) as NormalizeProcessOptionsInput,
    joinMapAnnotationPath,
  );
  return JSON.stringify({ ...normalized, mode: 'native', plugins });
}

function rejectMapCallback(map: NativeProcessOptions['map']): void {
  if (!map || typeof map !== 'object' || typeof map.annotation !== 'function') return;
  throw new NativeExecutionError(
    'INVALID_PLUGIN_OPTIONS',
    'processNative does not accept map callbacks',
    { path: 'map.annotation' },
  );
}

function decodeBulkResult(options: NativeProcessOptions, payload: string): CssOutput {
  const result = JSON.parse(payload) as CssOutput;
  if (!result.diagnostics || result.diagnostics.mode !== 'native') {
    throw new NativeExecutionError(
      'UNSUPPORTED_CAPABILITY',
      'this native addon does not support native plugins; rebuild @postcss-go/core',
    );
  }
  const expected = options.plugins.map((plugin) => plugin.name);
  const actual = result.diagnostics.plugins ?? [];
  if (expected.length !== actual.length || expected.some((name, index) => name !== actual[index])) {
    throw new NativeExecutionError(
      'UNSUPPORTED_CAPABILITY',
      'native addon ran a different plugin plan than requested',
    );
  }
  return {
    css: result.css,
    map: result.map,
    mapFile: result.mapFile,
    messages: result.messages ?? [],
    diagnostics: {
      ...result.diagnostics,
      // CSS-only native never materializes a JS AST or runs JS plugin callbacks.
      visits: 0,
      boundaryCalls: 0,
      snapshotReads: 0,
      snapshotBytes: 0,
      jsWrappers: 0,
      jsCallbacks: 0,
    },
  };
}

function normalizeBulkError(css: string, options: NativeProcessOptions, error: unknown): Error {
  if (error instanceof NativeExecutionError || error instanceof CssSyntaxError) return error;
  if (error instanceof Error && error.message.startsWith(nativeErrorPrefix)) {
    return nativeErrorFromPayload(error.message.slice(nativeErrorPrefix.length));
  }
  if (error instanceof Error && error.message.includes('postcss-go:css-syntax:')) {
    try {
      throwStructuredSyntaxError(
        css,
        { from: options.from, to: options.to, map: options.map },
        error,
      );
    } catch (syntaxError) {
      return syntaxError instanceof Error ? syntaxError : error;
    }
  }
  return error instanceof Error ? error : new Error(String(error));
}

function nativeErrorFromPayload(payload: string): NativeExecutionError {
  try {
    const decoded = JSON.parse(payload) as {
      code?: string;
      message?: string;
      plugin?: string;
      stage?: string;
      event?: string;
      path?: string;
    };
    return new NativeExecutionError(
      decoded.code || 'PLUGIN_EXECUTION_FAILED',
      decoded.message || payload,
      {
        plugin: decoded.plugin,
        stage: decoded.stage,
        event: decoded.event,
        path: decoded.path,
      },
    );
  } catch {
    return new NativeExecutionError('PLUGIN_EXECUTION_FAILED', payload);
  }
}
