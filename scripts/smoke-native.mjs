#!/usr/bin/env node

/**
 * Packs @postcss-go/core and the requested native platform package, installs both
 * tarballs into a clean directory, and exercises the public async/sync APIs
 * (including a Worker Thread). CI uses this so the published layout is tested,
 * not node-gyp's local build directory.
 *
 * When POSTCSS_GO_NATIVE_TUPLE is a Darwin addon for a different host arch,
 * the runtime smoke cannot load the binary. The packed artifact is checked
 * for the expected Mach-O architecture instead.
 */
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { Worker } from 'node:worker_threads';
import {
  currentNativePackageName,
  currentNativeTuple,
  requestedNativeTuple,
} from './native-platforms.mjs';

const repoRoot = resolve(import.meta.dirname, '..');
const isWindows = process.platform === 'win32';
const pnpm = isWindows ? 'pnpm.cmd' : 'pnpm';
const npm = isWindows ? 'npm.cmd' : 'npm';

function run(command, args, options = {}) {
  execFileSync(command, args, {
    cwd: repoRoot,
    encoding: 'utf8',
    stdio: 'inherit',
    shell: isWindows,
    ...options,
  });
}

async function smoke(packageName, cwd) {
  const api = await import(packageName);
  const expectedNativePackage = currentNativePackageName();
  const installedRequire = createRequire(resolve(cwd, 'package.json'));
  try {
    installedRequire(expectedNativePackage);
  } catch (error) {
    throw new Error(
      `postcss-go: failed to load ${expectedNativePackage}: ${error instanceof Error ? error.stack : String(error)}`,
      { cause: error },
    );
  }

  assert.equal(
    api.isNativeBridgeAvailable(),
    true,
    'native bridge must load from the packed package',
  );
  assert.equal(
    api.getBackendCapabilities().synchronous?.backend,
    'native',
    'packed sync backend must be native',
  );
  assert.equal(
    api.getBackendCapabilities().asynchronous?.backend,
    'native',
    'packed async backend must be native',
  );

  const manifest = installedRequire('@postcss-go/core/native-plugins.json');
  assert.equal(Array.isArray(manifest), true, 'native plugin manifest must be an array');
  const manifestNames = manifest.map((entry) => entry.name).sort();
  assert.deepEqual(
    manifestNames,
    [
      '@postcss-go/discard-comments',
      '@postcss-go/discard-empty',
      '@postcss-go/import',
      '@postcss-go/nested',
    ],
    'packed native plugin manifest must include all built-in native plugins',
  );

  const syncRoot = api.parseSync('a{color:red}', { from: 'sync.css' });
  assert.equal(syncRoot.type, 'root');
  assert.equal(api.stringifySync(syncRoot), 'a{color:red}');
  assert.equal(api.processSync('a{color:red}').css, 'a{color:red}');
  assert.equal(api.noWorkSync('a{color:red}').css, 'a{color:red}');

  const nativePlugins = [
    api.nativePlugin('@postcss-go/discard-comments'),
    api.nativePlugin('@postcss-go/discard-empty'),
  ];
  const nativeSync = api.processNativeSync('/* drop */ a{color:red} b{}', {
    plugins: nativePlugins,
  });
  assert.equal(nativeSync.css.includes('drop'), false);
  assert.equal(nativeSync.css.includes('b{}'), false);
  assert.equal(nativeSync.css.includes('a{color:red}'), true);

  const asyncRoot = await api.parse('b{color:blue}', { from: 'async.css' });
  assert.equal(asyncRoot.type, 'root');
  assert.equal(await api.stringify(asyncRoot), 'b{color:blue}');
  assert.equal((await api.process('b{color:blue}')).css, 'b{color:blue}');
  assert.equal((await api.noWork('b{color:blue}')).css, 'b{color:blue}');

  const nativeAsync = await api.processNative('/* drop */ a{color:red} b{}', {
    plugins: nativePlugins,
  });
  assert.equal(nativeAsync.css, nativeSync.css);

  const staged = await api.processPipeline('/* drop */ a{color:red} b{}', {
    mode: 'staged',
    stages: [
      { kind: 'native', plugins: nativePlugins },
      {
        kind: 'js',
        plugins: [
          {
            postcssPlugin: 'smoke-staged',
            Once(root) {
              root.walkDecls((decl) => {
                decl.value = 'blue';
              });
            },
          },
        ],
      },
    ],
  });
  assert.equal(staged.css.includes('drop'), false);
  assert.equal(staged.css.includes('b{}'), false);
  assert.equal(staged.css.includes('color:blue'), true);

  const compatTrace = [];
  const compat = await api.processPipeline('/* drop */ a{color:red} b{}', {
    mode: 'compat',
    plugins: [
      {
        postcssPlugin: 'smoke-compat-before',
        OnceExit(root) {
          compatTrace.push(root.nodes[0]?.type);
        },
      },
      api.nativePlugin('@postcss-go/discard-comments'),
      {
        postcssPlugin: 'smoke-compat-between',
        OnceExit(root) {
          compatTrace.push(root.nodes[0]?.type);
        },
      },
      api.nativePlugin('@postcss-go/discard-empty'),
      {
        postcssPlugin: 'smoke-compat-after',
        OnceExit(root) {
          compatTrace.push(String(root.nodes.length));
        },
      },
    ],
  });
  assert.deepEqual(compatTrace, ['comment', 'rule', '1']);
  assert.equal(compat.css.includes('drop'), false);
  assert.equal(compat.css.includes('b{}'), false);

  await new Promise((resolvePromise, reject) => {
    const worker = new Worker(
      `
      const { parentPort, workerData } = require('node:worker_threads');
      (async () => {
        const api = await import(workerData.packageName);
        const root = api.parseSync('w{display:block}');
        if (api.stringifySync(root) !== 'w{display:block}') {
          throw new Error('Worker sync native smoke failed');
        }
        const result = await api.process('w{display:block}');
        const nativePlugins = [
          api.nativePlugin('@postcss-go/discard-comments'),
          api.nativePlugin('@postcss-go/discard-empty'),
        ];
        const nativeSync = api.processNativeSync('/* drop */ w{display:block} e{}', {
          plugins: nativePlugins,
        });
        const nativeAsync = await api.processNative('/* drop */ w{display:block} e{}', {
          plugins: nativePlugins,
        });
        if (
          nativeSync.css !== nativeAsync.css ||
          nativeSync.css.includes('drop') ||
          nativeSync.css.includes('e{}') ||
          !nativeSync.css.includes('w{display:block}')
        ) {
          throw new Error('Worker native plugin smoke failed: ' + nativeSync.css);
        }
        parentPort.postMessage(result.css);
        parentPort.close();
      })().catch((error) => { throw error; });
    `,
      { eval: true, workerData: { packageName } },
    );
    worker.once('error', reject);
    worker.once('message', async (css) => {
      try {
        assert.equal(css, 'w{display:block}');
        await worker.terminate();
        resolvePromise();
      } catch (error) {
        reject(error);
      }
    });
  });
}

function removeStaging(path) {
  try {
    rmSync(path, {
      recursive: true,
      force: true,
      maxRetries: isWindows ? 5 : 0,
      retryDelay: 50,
    });
  } catch (error) {
    // Windows keeps libpostcssgo.dll mapped in this process after a successful
    // smoke, so unlink fails with EPERM. The runner temp dir is discarded.
    const code = error && typeof error === 'object' && 'code' in error ? error.code : undefined;
    if (isWindows && (code === 'EPERM' || code === 'EBUSY' || code === 'ENOTEMPTY')) {
      return;
    }
    throw error;
  }
}

function assertDarwinAddonArch(addonPath, tuple) {
  const expected =
    tuple === 'darwin-arm64' ? 'arm64' : tuple === 'darwin-x64' ? 'x86_64' : undefined;
  if (!expected) {
    throw new Error(`postcss-go: cannot verify Mach-O architecture for ${tuple}`);
  }
  const description = execFileSync('file', [addonPath], { encoding: 'utf8' });
  const unexpected = expected === 'arm64' ? 'x86_64' : 'arm64';
  if (!description.includes(expected) || description.includes(unexpected)) {
    throw new Error(`postcss-go: expected ${expected} Mach-O addon, got: ${description.trim()}`);
  }
  const lipo = execFileSync('lipo', ['-info', addonPath], { encoding: 'utf8' });
  if (!lipo.includes(expected)) {
    throw new Error(`postcss-go: expected ${expected} Mach-O addon, got: ${lipo.trim()}`);
  }
}

const tuple = requestedNativeTuple();
const hostTuple = currentNativeTuple();
const staging = mkdtempSync(resolve(tmpdir(), 'postcss-go-native-pack-'));
try {
  const nativePackageDir = resolve(repoRoot, 'npm/postcss-go', tuple);
  const addonPath = resolve(nativePackageDir, `postcss-go.${tuple}.node`);
  if (!existsSync(addonPath)) {
    throw new Error(`postcss-go: native addon output missing: ${addonPath}`);
  }

  const directories = [resolve(repoRoot, 'packages/postcss-go'), nativePackageDir];
  for (const directory of directories) {
    run(pnpm, ['--dir', directory, 'pack', '--pack-destination', staging]);
  }

  const tarballs = directories.map((directory) => {
    const pkg = JSON.parse(readFileSync(resolve(directory, 'package.json'), 'utf8'));
    return resolve(staging, `${pkg.name.replace('@', '').replace('/', '-')}-${pkg.version}.tgz`);
  });

  if (tuple !== hostTuple) {
    if (!tuple.startsWith('darwin-') || !hostTuple.startsWith('darwin-')) {
      throw new Error(`postcss-go: cannot smoke ${tuple} on ${hostTuple}`);
    }
    // npm refuses to install a package whose cpu field does not match the host.
    const extractDir = resolve(staging, 'extracted-native');
    mkdirSync(extractDir, { recursive: true });
    run('tar', ['-xzf', tarballs[1], '-C', extractDir]);
    const packedAddon = resolve(extractDir, 'package', `postcss-go.${tuple}.node`);
    if (!existsSync(packedAddon)) {
      throw new Error(`postcss-go: packed native addon missing: ${packedAddon}`);
    }
    assertDarwinAddonArch(addonPath, tuple);
    assertDarwinAddonArch(packedAddon, tuple);
    console.log(
      `postcss-go: native package cross-compile check passed for ${tuple} on ${hostTuple}`,
    );
  } else {
    writeFileSync(
      resolve(staging, 'package.json'),
      `${JSON.stringify({ name: 'native-pack-staging', private: true }, null, 2)}\n`,
    );
    run(npm, ['install', '--ignore-scripts', '--no-audit', '--no-fund', ...tarballs], {
      cwd: staging,
    });
    const installedEntry = pathToFileURL(
      resolve(staging, 'node_modules/@postcss-go/core/dist/index.js'),
    ).href;
    await smoke(installedEntry, staging);
    console.log(`postcss-go: native package smoke passed for ${process.platform}-${process.arch}`);
  }
} finally {
  removeStaging(staging);
}
