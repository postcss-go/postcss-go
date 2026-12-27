import type { ProcessOptions } from './types.js';

const nativePluginBrand = Symbol.for('postcss-go.nativePlugin');

export type Json = null | boolean | number | string | Json[] | { [key: string]: Json };

/** Branded native plugin description. A plain `{ kind: 'native' }` object is not a spec. */
export type NativePluginSpec = {
  readonly kind: 'native';
  readonly name: string;
  readonly version?: string;
  readonly options?: Readonly<Record<string, Json>>;
  readonly [nativePluginBrand]: true;
};

export interface ProcessingMessage {
  [key: string]: unknown;
  file?: string;
  parent?: string;
  dir?: string;
  glob?: string;
  content?: string | Uint8Array;
  encoding?: string;
  type: string;
  text?: string;
  plugin?: string;
}

export interface ExecutionDiagnostics {
  mode: string;
  plugins: string[];
  /** JS plugin visitor callbacks observed during this run (0 for CSS-only native). */
  visits?: number;
  /** Native prepare/invoke/release and patch flushes across the handle boundary. */
  boundaryCalls?: number;
  /** Go→JS snapshot page reads (0 for CSS-only native). */
  snapshotReads?: number;
  /** UTF-16 code units transferred in snapshot payloads (0 for CSS-only native). */
  snapshotBytes?: number;
  /** JS AST wrappers created for this session (0 for CSS-only native). */
  jsWrappers?: number;
  /** JS plugin callbacks that ran (0 for CSS-only native). */
  jsCallbacks?: number;
}

/** CSS-only native result. There is no root and no JS AST. */
export interface CssOutput {
  css: string;
  map?: string;
  mapFile?: string;
  messages: ProcessingMessage[];
  diagnostics?: ExecutionDiagnostics;
}

export interface NativeProcessOptions {
  plugins: readonly NativePluginSpec[];
  from?: string;
  to?: string;
  map?: ProcessOptions['map'];
}

export class NativeExecutionError extends Error {
  readonly code: string;
  readonly plugin?: string;
  readonly stage?: string;
  readonly event?: string;
  readonly path?: string;

  constructor(
    code: string,
    message: string,
    details: { plugin?: string; stage?: string; event?: string; path?: string } = {},
  ) {
    super(message);
    this.name = 'NativeExecutionError';
    this.code = code;
    this.plugin = details.plugin;
    this.stage = details.stage;
    this.event = details.event;
    this.path = details.path;
  }
}

/** Create a branded native plugin spec. Options must be JSON values. */
export function nativePlugin(
  name: string,
  options?: Record<string, Json>,
  version?: string,
): NativePluginSpec {
  if (typeof name !== 'string' || name === '') {
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'native plugin name is required', {
      path: 'name',
    });
  }
  if (version !== undefined && (typeof version !== 'string' || version === '')) {
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'version must be a non-empty string', {
      path: 'version',
    });
  }
  if (
    options !== undefined &&
    (options === null || typeof options !== 'object' || Array.isArray(options))
  ) {
    throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', 'options must be a JSON object', {
      path: 'options',
    });
  }
  const checked =
    options === undefined ? undefined : (assertJson(options, 'options') as Record<string, Json>);
  return Object.freeze({
    kind: 'native' as const,
    name,
    ...(version === undefined ? {} : { version }),
    ...(checked === undefined ? {} : { options: checked }),
    [nativePluginBrand]: true as const,
  });
}

export function isNativePluginSpec(value: unknown): value is NativePluginSpec {
  return (
    typeof value === 'object' &&
    value !== null &&
    (value as { [nativePluginBrand]?: unknown })[nativePluginBrand] === true
  );
}

function assertJson(value: unknown, path: string, seen = new WeakSet<object>()): Json {
  if (value === null) return null;
  switch (typeof value) {
    case 'boolean':
    case 'string':
      return value;
    case 'number':
      if (!Number.isFinite(value)) {
        throw new NativeExecutionError(
          'INVALID_PLUGIN_OPTIONS',
          `${path} must be a finite number`,
          {
            path,
          },
        );
      }
      return value;
    case 'bigint':
    case 'function':
    case 'symbol':
    case 'undefined':
      throw new NativeExecutionError(
        'INVALID_PLUGIN_OPTIONS',
        `${path} is not a JSON value (${typeof value})`,
        { path },
      );
    case 'object': {
      if (seen.has(value)) {
        throw new NativeExecutionError(
          'INVALID_PLUGIN_OPTIONS',
          `${path} contains a circular value`,
          {
            path,
          },
        );
      }
      seen.add(value);
      try {
        if (Array.isArray(value)) {
          return Object.freeze(
            Array.from(value, (item, index) => assertJson(item, `${path}[${index}]`, seen)),
          ) as unknown as Json[];
        }
        const prototype = Object.getPrototypeOf(value);
        if (prototype !== Object.prototype && prototype !== null) {
          throw new NativeExecutionError(
            'INVALID_PLUGIN_OPTIONS',
            `${path} must be a plain JSON object`,
            { path },
          );
        }
        const record: { [key: string]: Json } = Object.create(null);
        for (const key of Reflect.ownKeys(value)) {
          if (typeof key !== 'string') {
            throw new NativeExecutionError(
              'INVALID_PLUGIN_OPTIONS',
              `${path} contains a symbol key`,
              { path },
            );
          }
          const property = Object.getOwnPropertyDescriptor(value, key)!;
          if (!('value' in property)) {
            throw new NativeExecutionError(
              'INVALID_PLUGIN_OPTIONS',
              `${path}.${key} must not be an accessor`,
              { path: `${path}.${key}` },
            );
          }
          record[key] = assertJson(property.value, `${path}.${key}`, seen);
        }
        return Object.freeze(record);
      } finally {
        seen.delete(value);
      }
    }
    default:
      throw new NativeExecutionError('INVALID_PLUGIN_OPTIONS', `${path} is not a JSON value`, {
        path,
      });
  }
}
