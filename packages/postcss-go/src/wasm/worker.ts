type WasmRequest = {
  id: number;
  method: 'parse' | 'process' | 'noWork' | 'stringify' | 'native';
  params: unknown;
};

type GoRuntime = {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
};

type WasmGlobal = typeof globalThis & {
  Go?: new () => GoRuntime;
  postcssGoWasmRequest?: (request: string) => string;
  postMessage(message: unknown): void;
};

const scope = globalThis as WasmGlobal & {
  onmessage: ((event: MessageEvent) => void) | null;
};

let ready: Promise<void> | null = null;
let bootstrapState: 'idle' | 'pending' | 'ready' = 'idle';

scope.onmessage = (event) => {
  if (!event.data || typeof event.data !== 'object') return;
  const message = event.data as
    | WasmRequest
    | { type: 'init'; wasmUrl?: string; wasmExecUrl?: string }
    | { type: 'shutdown' };
  if ('type' in message && message.type === 'shutdown') {
    return;
  }
  if ('type' in message && message.type === 'init') {
    // Ignore duplicate init while booting or after a successful ready.
    // Failed boots reset to idle so callers can retry with corrected URLs.
    if (bootstrapState !== 'idle') return;
    bootstrapState = 'pending';
    ready = initialize(message.wasmUrl, message.wasmExecUrl).then(
      () => {
        bootstrapState = 'ready';
      },
      (error) => {
        bootstrapState = 'idle';
        throw error;
      },
    );
    // Initialization errors are also observed by queued requests. Consume the
    // standalone branch so an init without a request cannot emit an unhandled
    // rejection after the runtime-error message has already been posted.
    void ready.catch(() => undefined);
    return;
  }

  void handleRequest(message as WasmRequest);
};

async function handleRequest(request: WasmRequest): Promise<void> {
  try {
    if (!ready) throw new Error('postcss-go WASM worker is not initialized');
    await ready;
    const handler = scope.postcssGoWasmRequest;
    if (!handler) throw new Error('postcss-go WASM request handler is unavailable');
    const params = request.params && typeof request.params === 'object' ? request.params : {};
    const response = JSON.parse(handler(JSON.stringify({ ...params, command: request.method })));
    if (response.error) {
      scope.postMessage({ id: request.id, error: response.error });
      return;
    }
    scope.postMessage({
      id: request.id,
      result:
        request.method === 'native'
          ? {
              css: response.css ?? '',
              map: response.map,
              mapFile: response.mapFile,
              messages: response.nativeMessages ?? [],
              diagnostics: response.diagnostics,
            }
          : request.method === 'stringify'
            ? {
                css: response.css ?? '',
                map: response.map,
                ...(response.mapFile ? { mapFile: response.mapFile } : {}),
              }
            : request.method === 'parse'
              ? { root: response.root }
              : request.method === 'noWork'
                ? {
                    css: response.css ?? '',
                    map: response.map,
                    ...(response.mapFile ? { mapFile: response.mapFile } : {}),
                  }
                : {
                    css: response.css ?? '',
                    map: response.map,
                    ...(response.mapFile ? { mapFile: response.mapFile } : {}),
                    root: response.root,
                    messages: response.messages ?? [],
                  },
    });
  } catch (error) {
    scope.postMessage({
      id: request.id,
      error: {
        message: error instanceof Error ? error.message : String(error),
        name: 'WasmWorkerError',
      },
    });
  }
}

async function initialize(wasmUrl?: string, wasmExecUrl?: string): Promise<void> {
  try {
    if (!wasmUrl || !wasmExecUrl) throw new Error('wasmUrl and wasmExecUrl are required');
    const importScripts = (
      globalThis as typeof globalThis & {
        importScripts?: (...urls: string[]) => void;
      }
    ).importScripts;
    if (!importScripts) {
      throw new Error(
        'postcss-go WASM worker requires a classic Worker with importScripts; module Workers are unsupported',
      );
    }
    importScripts(wasmExecUrl);
    if (!scope.Go) throw new Error('Go WASM runtime is unavailable');

    const go = new scope.Go();
    const response = await fetch(wasmUrl);
    if (!response.ok) {
      throw new Error(`Failed to fetch WASM from ${wasmUrl}: HTTP ${response.status}`);
    }
    const { instance } = await instantiateWasm(response, go.importObject);
    void go.run(instance).catch((error) => {
      scope.postcssGoWasmRequest = undefined;
      bootstrapState = 'idle';
      ready = Promise.reject(error instanceof Error ? error : new Error(String(error)));
      // Avoid unhandled rejection from the replaced ready promise.
      void ready.catch(() => undefined);
      scope.postMessage({
        type: 'runtime-error',
        error: {
          message: error instanceof Error ? error.message : String(error),
          name: 'WasmWorkerError',
        },
      });
    });
    for (let attempt = 0; attempt < 100; attempt += 1) {
      if (scope.postcssGoWasmRequest) {
        scope.postMessage({ type: 'ready' });
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    throw new Error('postcss-go WASM request handler did not initialize');
  } catch (error) {
    scope.postMessage({
      type: 'runtime-error',
      error: {
        message: error instanceof Error ? error.message : String(error),
        name: 'WasmWorkerError',
      },
    });
    throw error;
  }
}

async function instantiateWasm(
  response: Response,
  importObject: WebAssembly.Imports,
): Promise<WebAssembly.WebAssemblyInstantiatedSource> {
  if (
    typeof WebAssembly.instantiateStreaming === 'function' &&
    typeof response.clone === 'function'
  ) {
    try {
      return await WebAssembly.instantiateStreaming(response.clone(), importObject);
    } catch {
      // Servers frequently omit application/wasm. Retry from bytes so those
      // deployments remain compatible while correct MIME types get streaming.
    }
  }
  const bytes = await response.arrayBuffer();
  return WebAssembly.instantiate(bytes, importObject);
}
