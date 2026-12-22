import { execFile, spawn, type ChildProcess } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import net, { type AddressInfo } from 'node:net';
import path from 'node:path';
import { promisify } from 'node:util';
import { expect, test as base, type BrowserContext, type Page, type Request } from '@playwright/test';
import { Client as PgClient } from 'pg';
import {
  ApiTestClient,
  ApiTestError,
  apiSeed,
  confirmStepUpDialog,
  dismissAllToasts,
  expectToast,
  generateInvalidTotpCode,
  loginViaAPI,
  loginViaUI,
  resetRuntimeSettings,
  resetTestState,
  stepUpViaAPI,
  waitForSafeTotpWindow,
} from './auth';
import {
  createMockAgentClient,
  MockAgentServer,
  type MockAgentFaultOptions,
  type MockAgentHandle,
} from './mock-agent';
import { RFC_PROBE_URL } from './test-data';

import {
  assertNoSymlinksOnPath,
  DEFAULT_RUNTIME_FILE_PATH,
  EXAMPLE_PROVIDER_BIN_PATH,
  REPO_ROOT,
  resolveRuntimeFilePath,
  resolveScratchTmpDir,
  SCRATCH_TMP_DIR,
  SCREENSHOT_DIR,
  WAYGATE_AGENT_BIN_PATH,
  WAYGATED_BIN_PATH,
  WEB_ROOT,
} from './paths';

const execFileAsync = promisify(execFile);

export {
  assertNoSymlinksOnPath,
  DEFAULT_RUNTIME_FILE_PATH,
  REPO_ROOT,
  resolveRuntimeFilePath,
  resolveScratchTmpDir,
  SCRATCH_TMP_DIR,
  SCREENSHOT_DIR,
  WAYGATE_AGENT_BIN_PATH,
  WAYGATED_BIN_PATH,
  WEB_ROOT,
};

export const DEFAULT_ADMIN_USERNAME = 'e2eadmin';
export const DEFAULT_ADMIN_PASSWORD = 'E2eAdminPass!2026';
export const DEFAULT_CERT_NAMES = ['mock-node-1', 'mock-node-2', 'mock-node-3'] as const;

export interface RuntimeMetadata {
  runId: string;
  runDir: string;
  dataDir: string;
  pkiDir: string;
  dbSchema: string;
  baseURL: string;
  adminApiUrl: string;
  subUrl: string;
  adminPort: number;
  subPort: number;
  tunnelPort?: number;
  tunnelUrl?: string;
  vitePort: number;
  agentPort: number;
  agentAddr: string;
  secondaryAgentPort: number;
  secondaryAgentAddr: string;
  tertiaryAgentPort: number;
  tertiaryAgentAddr: string;
  mockAgentControlUrl?: string;
  secondaryMockAgentControlUrl?: string;
  tertiaryMockAgentControlUrl?: string;
  adminUsername: string;
  adminPassword: string;
  waygatedPid?: number;
  vitePid?: number;
  ownerPid?: number;
}

export interface StartHarnessOptions {
  runId?: string;
  cleanExisting?: boolean;
  unreachableApi?: boolean;
  withVite?: boolean;
  withReverseTunnel?: boolean;
  withAgentControlServer?: boolean;
  withExamplePlugins?: boolean;
  keepRunDirOnStop?: boolean;
  certNames?: string[];
  adminUsername?: string;
  adminPassword?: string;
  metricsIntervalSec?: number;
  agentTimeoutSec?: number;
  providersDir?: string;
  allowUnsafeRawConfig?: boolean;
}

export interface AdditionalMockAgentOptions {
  certName?: string;
  port?: number;
  withControlServer?: boolean;
  initialOptions?: Partial<MockAgentFaultOptions>;
}

export interface HarnessInstance {
  readonly metadata: RuntimeMetadata;
  readonly baseURL: string;
  readonly adminApiUrl: string;
  readonly subUrl: string;
  readonly agentAddr: string;
  readonly secondaryAgentAddr: string;
  readonly tertiaryAgentAddr: string;
  readonly adminCredentials: { username: string; password: string };
  readonly pkiDir: string;
  readonly dataDir: string;
  readonly mockAgent: MockAgentHandle;
  readonly secondaryMockAgent: MockAgentHandle;
  readonly tertiaryMockAgent: MockAgentHandle;
  readonly isUnreachableMode: boolean;
  startAdditionalMockAgent(options?: AdditionalMockAgentOptions): Promise<MockAgentServer>;
  setUnreachableApi(unreachable: boolean): Promise<void>;
  recoverFromUnreachable(): Promise<void>;
  getLogs(): { waygated: string; vite: string };
  stop(): Promise<void>;
}

export type HarnessContext = HarnessInstance;

function appendBoundedLog(current: string, chunk: Buffer | string, maxChars = 24_000): string {
  const next = current + chunk.toString();
  return next.length > maxChars ? next.slice(next.length - maxChars) : next;
}

const PG_SCHEMA_IDENT_RE = /^[a-z][a-z0-9_]{0,62}$/;

function getTestDatabaseUrl(): string {
  const raw = process.env.WAYGATE_TEST_DATABASE_URL?.trim();
  if (!raw) {
    throw new Error(
      'WAYGATE_TEST_DATABASE_URL is required for E2E tests (run `make test-db-up` or set WAYGATE_TEST_DATABASE_URL).',
    );
  }
  return raw;
}

function buildSchemaName(runId: string): string {
  const sanitized = runId
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 28);
  const suffix = crypto.randomBytes(4).toString('hex');
  const name = `e2e_${sanitized || 'run'}_${suffix}`;
  if (!PG_SCHEMA_IDENT_RE.test(name)) {
    throw new Error(`Invalid generated PostgreSQL schema name: ${name}`);
  }
  return name;
}

function withSearchPath(baseUrl: string, schema: string): string {
  if (!PG_SCHEMA_IDENT_RE.test(schema)) {
    throw new Error(`Invalid PostgreSQL schema name: ${schema}`);
  }
  const parsed = new URL(baseUrl);
  parsed.searchParams.set('search_path', schema);
  return parsed.toString();
}

async function withPgClient<T>(baseUrl: string, fn: (client: PgClient) => Promise<T>): Promise<T> {
  const client = new PgClient({ connectionString: baseUrl });
  await client.connect();
  try {
    return await fn(client);
  } finally {
    await client.end().catch(() => undefined);
  }
}

async function createIsolatedSchema(baseUrl: string, schema: string): Promise<void> {
  if (!PG_SCHEMA_IDENT_RE.test(schema)) {
    throw new Error(`Invalid PostgreSQL schema name: ${schema}`);
  }
  await withPgClient(baseUrl, async (client) => {
    await client.query(`CREATE SCHEMA "${schema}"`);
  });
}

async function recreateIsolatedSchema(baseUrl: string, schema: string): Promise<void> {
  if (!PG_SCHEMA_IDENT_RE.test(schema)) {
    throw new Error(`Invalid PostgreSQL schema name: ${schema}`);
  }
  await withPgClient(baseUrl, async (client) => {
    await client.query(`DROP SCHEMA IF EXISTS "${schema}" CASCADE`);
    await client.query(`CREATE SCHEMA "${schema}"`);
  });
}

async function dropIsolatedSchema(baseUrl: string | undefined, schema: string | undefined): Promise<void> {
  if (!baseUrl || !schema || !PG_SCHEMA_IDENT_RE.test(schema)) {
    return;
  }
  await withPgClient(baseUrl, async (client) => {
    await client.query(`DROP SCHEMA IF EXISTS "${schema}" CASCADE`);
  });
}

function buildWaygatedEnv(overrides: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env };
  delete env.WAYGATE_DATABASE_URL_FILE;
  delete env.DATABASE_URL;
  return {
    ...env,
    ...overrides,
  };
}

export async function allocateDistinctPorts(count: number): Promise<number[]> {
  const servers: net.Server[] = [];
  const ports: number[] = [];
  try {
    for (let i = 0; i < count; i += 1) {
      const server = net.createServer();
      await new Promise<void>((resolve, reject) => {
        server.once('error', reject);
        server.listen(0, '127.0.0.1', () => {
          server.off('error', reject);
          resolve();
        });
      });
      servers.push(server);
      ports.push((server.address() as AddressInfo).port);
    }
    return ports;
  } finally {
    await Promise.all(
      servers.map(
        (srv) =>
          new Promise<void>((resolve) => {
            srv.close(() => resolve());
          }),
      ),
    );
  }
}

const REPO_WAYGATED_BIN_PATH = path.join(REPO_ROOT, 'bin', 'waygated');
const PKI_CACHE_DIR = path.join(SCRATCH_TMP_DIR, 'pki-cache');

const STATIC_MIME_TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.mjs': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.json': 'application/json; charset=utf-8',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.txt': 'text/plain; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
};

let cachedWaygatedEmbedInfo: { binPath: string; embedded: boolean } | null = null;
let pkiCacheReadyPromise: Promise<void> | null = null;

async function isBinaryEmbedweb(binPath: string): Promise<boolean> {
  if (cachedWaygatedEmbedInfo && cachedWaygatedEmbedInfo.binPath === binPath) {
    return cachedWaygatedEmbedInfo.embedded;
  }
  try {
    const { stdout } = await execFileAsync(binPath, ['--version'], { cwd: REPO_ROOT, timeout: 10_000 });
    const embedded = stdout.includes('web_embedded=true');
    cachedWaygatedEmbedInfo = { binPath, embedded };
    return embedded;
  } catch {
    return false;
  }
}

function isExecutableFile(filePath: string): boolean {
  if (!fs.existsSync(filePath)) return false;
  const stat = fs.statSync(filePath);
  return stat.isFile() && (stat.mode & 0o111) !== 0;
}

export async function ensureWaygatedBinary(forceRebuild = false): Promise<string> {
  fs.mkdirSync(SCRATCH_TMP_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(SCRATCH_TMP_DIR);

  const hasWebDist = fs.existsSync(path.join(WEB_ROOT, 'dist', 'index.html'));
  const configuredBin = process.env.WAYGATE_E2E_BIN?.trim();
  if (configuredBin && isExecutableFile(configuredBin)) {
    return configuredBin;
  }

  if (!forceRebuild) {
    if (isExecutableFile(WAYGATED_BIN_PATH)) {
      if (!hasWebDist || (await isBinaryEmbedweb(WAYGATED_BIN_PATH))) {
        return WAYGATED_BIN_PATH;
      }
    }
    if (isExecutableFile(REPO_WAYGATED_BIN_PATH)) {
      if (!hasWebDist || (await isBinaryEmbedweb(REPO_WAYGATED_BIN_PATH))) {
        return REPO_WAYGATED_BIN_PATH;
      }
    }
  }

  const buildArgs = hasWebDist
    ? ['build', '-trimpath', '-tags', 'embedweb', '-o', WAYGATED_BIN_PATH, './cmd/waygated']
    : ['build', '-trimpath', '-o', WAYGATED_BIN_PATH, './cmd/waygated'];

  await execFileAsync('go', buildArgs, {
    cwd: REPO_ROOT,
    timeout: 120_000,
  });
  cachedWaygatedEmbedInfo = { binPath: WAYGATED_BIN_PATH, embedded: hasWebDist };

  return WAYGATED_BIN_PATH;
}

function enforcePkiPermissions(rootDir: string): void {
  fs.chmodSync(rootDir, 0o700);
  for (const entry of fs.readdirSync(rootDir, { withFileTypes: true })) {
    const full = path.join(rootDir, entry.name);
    if (entry.isDirectory()) {
      enforcePkiPermissions(full);
    } else if (entry.isFile()) {
      fs.chmodSync(full, 0o600);
    }
  }
}

async function ensureCachedPkiDir(binPath: string): Promise<string> {
  const readyMarker = path.join(PKI_CACHE_DIR, 'nodes', 'mock-node-3.crt');
  if (fs.existsSync(readyMarker)) {
    return PKI_CACHE_DIR;
  }
  if (!pkiCacheReadyPromise) {
    pkiCacheReadyPromise = (async () => {
      const uniqueTag = `${process.pid}-${crypto.randomBytes(4).toString('hex')}`;
      const stagingPkiDir = path.join(SCRATCH_TMP_DIR, `pki-cache-staging-${uniqueTag}`);
      const initDataDir = path.join(SCRATCH_TMP_DIR, `pki-cache-data-${uniqueTag}`);
      fs.mkdirSync(initDataDir, { recursive: true, mode: 0o700 });
      try {
        const baseEnv = buildWaygatedEnv({
          WAYGATE_DATA_DIR: initDataDir,
          WAYGATE_PKI_DIR: stagingPkiDir,
        });
        await runWaygatedCli(binPath, ['pki', 'init', '--pki-dir', stagingPkiDir], baseEnv);
        for (const certName of DEFAULT_CERT_NAMES) {
          await runWaygatedCli(
            binPath,
            ['pki', 'issue-node', '--pki-dir', stagingPkiDir, '--name', certName, '--ip', '127.0.0.1'],
            baseEnv,
          );
        }
        enforcePkiPermissions(stagingPkiDir);
        try {
          fs.renameSync(stagingPkiDir, PKI_CACHE_DIR);
        } catch (renameErr) {
          // Another concurrent run may have populated PKI_CACHE_DIR first.
          if (!fs.existsSync(readyMarker)) {
            throw renameErr;
          }
          fs.rmSync(stagingPkiDir, { recursive: true, force: true });
        }
      } catch (err) {
        fs.rmSync(stagingPkiDir, { recursive: true, force: true });
        throw err;
      } finally {
        fs.rmSync(initDataDir, { recursive: true, force: true });
      }
    })().catch((err) => {
      pkiCacheReadyPromise = null;
      throw err;
    });
  }
  await pkiCacheReadyPromise;
  return PKI_CACHE_DIR;
}

async function startStaticSpaProxy(
  distDir: string,
  apiTargetPort: number,
  listenPort: number,
): Promise<http.Server> {
  const indexHtmlPath = path.join(distDir, 'index.html');
  const resolvedDist = path.resolve(distDir);
  const srv = http.createServer((req, res) => {
    const rawUrl = req.url ?? '/';
    const urlPath = rawUrl.split('?', 1)[0] ?? '/';
    if (urlPath.startsWith('/api/') || urlPath.startsWith('/sub/')) {
      const proxyReq = http.request(
        {
          hostname: '127.0.0.1',
          port: apiTargetPort,
          path: rawUrl,
          method: req.method,
          headers: { ...req.headers, host: `127.0.0.1:${apiTargetPort}` },
        },
        (proxyRes) => {
          res.writeHead(proxyRes.statusCode ?? 502, proxyRes.headers);
          proxyRes.pipe(res);
        },
      );
      proxyReq.on('error', () => {
        if (!res.headersSent) {
          const payload = JSON.stringify({ code: 'service_unavailable', error: 'control plane unreachable' });
          res.writeHead(503, { 'Content-Type': 'application/json; charset=utf-8' });
          res.end(payload);
        } else {
          res.end();
        }
      });
      req.pipe(proxyReq);
      return;
    }

    const rel = urlPath.replace(/^\/+/, '');
    const candidate = path.resolve(resolvedDist, rel || 'index.html');
    let targetFile = indexHtmlPath;
    if (candidate.startsWith(resolvedDist) && fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
      targetFile = candidate;
    }
    const ext = path.extname(targetFile).toLowerCase();
    res.writeHead(200, { 'Content-Type': STATIC_MIME_TYPES[ext] ?? 'application/octet-stream' });
    fs.createReadStream(targetFile).pipe(res);
  });

  await new Promise<void>((resolve, reject) => {
    srv.once('error', reject);
    srv.listen(listenPort, '127.0.0.1', () => {
      srv.off('error', reject);
      resolve();
    });
  });
  return srv;
}

export async function ensureWaygateAgentBinary(forceRebuild = false): Promise<string> {
  const overridePath = process.env.WAYGATE_E2E_AGENT_BIN?.trim();
  if (!forceRebuild && overridePath && fs.existsSync(overridePath)) {
    const stat = fs.statSync(overridePath);
    if (stat.isFile() && (stat.mode & 0o111) !== 0) {
      return overridePath;
    }
  }

  fs.mkdirSync(SCRATCH_TMP_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(SCRATCH_TMP_DIR);

  if (!forceRebuild && fs.existsSync(WAYGATE_AGENT_BIN_PATH)) {
    const stat = fs.statSync(WAYGATE_AGENT_BIN_PATH);
    if (stat.isFile() && (stat.mode & 0o111) !== 0) {
      return WAYGATE_AGENT_BIN_PATH;
    }
  }

  await execFileAsync('go', ['build', '-trimpath', '-o', WAYGATE_AGENT_BIN_PATH, './cmd/waygate-agent'], {
    cwd: REPO_ROOT,
    timeout: 120_000,
  });

  return WAYGATE_AGENT_BIN_PATH;
}

export async function ensureExampleProviderBinary(forceRebuild = false): Promise<string> {
  fs.mkdirSync(SCRATCH_TMP_DIR, { recursive: true, mode: 0o700 });
  assertNoSymlinksOnPath(SCRATCH_TMP_DIR);

  if (!forceRebuild && fs.existsSync(EXAMPLE_PROVIDER_BIN_PATH)) {
    const stat = fs.statSync(EXAMPLE_PROVIDER_BIN_PATH);
    if (stat.isFile() && (stat.mode & 0o111) !== 0) {
      return EXAMPLE_PROVIDER_BIN_PATH;
    }
  }

  await execFileAsync(
    'go',
    ['build', '-trimpath', '-o', EXAMPLE_PROVIDER_BIN_PATH, './cmd/waygate-provider-example'],
    {
      cwd: REPO_ROOT,
      timeout: 120_000,
    },
  );

  return EXAMPLE_PROVIDER_BIN_PATH;
}

export async function ensureExampleProviderPluginDir(forceRebuild = false): Promise<string> {
  fs.mkdirSync(SCRATCH_TMP_DIR, { recursive: true, mode: 0o700 });
  const pluginDir = path.join(SCRATCH_TMP_DIR, 'example-providers-d');
  fs.mkdirSync(pluginDir, { recursive: true, mode: 0o750 });
  fs.chmodSync(pluginDir, 0o750);
  assertNoSymlinksOnPath(pluginDir);

  const vmPluginPath = path.join(pluginDir, 'example-vm');
  if (!forceRebuild && fs.existsSync(vmPluginPath)) {
    const stat = fs.statSync(vmPluginPath);
    if (stat.isFile() && (stat.mode & 0o111) !== 0) {
      return pluginDir;
    }
  }

  await execFileAsync('go', ['build', '-trimpath', '-o', vmPluginPath, './cmd/waygate-provider-example'], {
    cwd: REPO_ROOT,
    timeout: 120_000,
  });
  fs.chmodSync(vmPluginPath, 0o750);
  return pluginDir;
}

async function runWaygatedCli(
  binPath: string,
  args: string[],
  env: NodeJS.ProcessEnv,
  stdinText?: string,
): Promise<{ stdout: string; stderr: string }> {
  return new Promise((resolve, reject) => {
    const child = spawn(binPath, args, {
      cwd: REPO_ROOT,
      env,
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', (chunk: Buffer) => {
      stdout += chunk.toString('utf8');
    });
    child.stderr.on('data', (chunk: Buffer) => {
      stderr += chunk.toString('utf8');
    });
    child.once('error', reject);
    child.once('close', (code) => {
      if (code === 0) {
        resolve({ stdout, stderr });
      } else {
        reject(
          new Error(
            `waygated ${args.join(' ')} exited with code ${code ?? 'null'}\nstdout: ${stdout}\nstderr: ${stderr}`,
          ),
        );
      }
    });
    if (stdinText !== undefined) {
      child.stdin.write(stdinText);
    }
    child.stdin.end();
  });
}

async function waitForHttpStatus(
  url: string,
  expectedStatus: number,
  timeoutMs: number,
  checkBody?: (text: string) => boolean,
  getExitReason?: () => string | null,
): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  let lastError = 'timeout waiting for HTTP endpoint';

  while (Date.now() < deadline) {
    const exitReason = getExitReason?.();
    if (exitReason) {
      throw new Error(`Process exited before ${url} became ready: ${exitReason}`);
    }
    try {
      const res = await fetch(url, { signal: AbortSignal.timeout(2_000) });
      const text = await res.text();
      if (res.status === expectedStatus && (!checkBody || checkBody(text))) {
        return;
      }
      lastError = `unexpected status ${res.status}: ${text.slice(0, 200)}`;
    } catch (err) {
      lastError = err instanceof Error ? err.message : String(err);
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }

  throw new Error(`Timed out waiting for ${url} (${expectedStatus}): ${lastError}`);
}

export async function terminateChildProcess(child: ChildProcess | null, timeoutMs = 5_000): Promise<void> {
  if (!child || child.exitCode !== null || child.signalCode !== null) {
    return;
  }

  await new Promise<void>((resolve) => {
    let settled = false;
    const finish = (): void => {
      if (settled) return;
      settled = true;
      clearTimeout(killTimer);
      resolve();
    };

    child.once('exit', finish);
    const killTimer = setTimeout(() => {
      if (!settled && child.exitCode === null) {
        try {
          child.kill('SIGKILL');
        } catch {
          // Process already exited.
        }
        setTimeout(finish, 300);
      }
    }, timeoutMs);

    try {
      child.kill('SIGTERM');
    } catch {
      finish();
    }
  });
}

export async function terminatePid(pid: number | undefined, timeoutMs = 5_000): Promise<void> {
  if (!pid || !Number.isInteger(pid) || pid <= 0) return;
  try {
    process.kill(pid, 0);
  } catch {
    return;
  }

  try {
    process.kill(pid, 'SIGTERM');
  } catch {
    return;
  }

  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      process.kill(pid, 0);
    } catch {
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }

  try {
    process.kill(pid, 'SIGKILL');
  } catch {
    // Already exited.
  }
}

function isPidAlive(pid: number | undefined): boolean {
  if (!pid || !Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return (err as NodeJS.ErrnoException)?.code === 'EPERM';
  }
}

export async function cleanupStaleRuntimeFiles(scratchDir: string = SCRATCH_TMP_DIR): Promise<void> {
  if (!fs.existsSync(scratchDir)) return;
  let entries: string[];
  try {
    entries = fs.readdirSync(scratchDir);
  } catch {
    return;
  }
  for (const name of entries) {
    if (name !== 'e2e-runtime.json' && !(name.startsWith('e2e-shared-') && name.endsWith('.runtime.json'))) {
      continue;
    }
    const filePath = path.join(scratchDir, name);
    try {
      const meta = JSON.parse(fs.readFileSync(filePath, 'utf8')) as Partial<RuntimeMetadata>;
      const ownerPid = meta.ownerPid ?? meta.waygatedPid;
      if (isPidAlive(ownerPid)) {
        continue;
      }
      await cleanupRuntimeFile(filePath, meta.runId);
    } catch {
      await cleanupRuntimeFile(filePath);
    }
  }
}

export async function cleanupRuntimeFile(runtimeFile: string, fallbackRunId?: string): Promise<void> {
  if (fs.existsSync(runtimeFile)) {
    try {
      const meta = JSON.parse(fs.readFileSync(runtimeFile, 'utf8')) as Partial<RuntimeMetadata>;
      await terminatePid(meta.vitePid);
      await terminatePid(meta.waygatedPid);
      await dropIsolatedSchema(process.env.WAYGATE_TEST_DATABASE_URL?.trim(), meta.dbSchema).catch(
        () => undefined,
      );
      if (meta.runDir && fs.existsSync(meta.runDir)) {
        fs.rmSync(meta.runDir, { recursive: true, force: true });
      }
    } catch {
      // Best-effort cleanup if runtime file was partially written or corrupted.
    }
    fs.rmSync(runtimeFile, { force: true });
  }

  if (fallbackRunId) {
    const fallbackDir = path.join(SCRATCH_TMP_DIR, fallbackRunId);
    if (fs.existsSync(fallbackDir)) {
      fs.rmSync(fallbackDir, { recursive: true, force: true });
    }
  }
}

export async function startHarness(options: StartHarnessOptions = {}): Promise<HarnessInstance> {
  const baseDatabaseUrl = getTestDatabaseUrl();
  const binPath = await ensureWaygatedBinary();
  const runId = options.runId ?? `run-${Date.now().toString(36)}-${crypto.randomBytes(3).toString('hex')}`;
  const dbSchema = buildSchemaName(runId);
  const databaseUrl = withSearchPath(baseDatabaseUrl, dbSchema);
  const runDir = path.join(SCRATCH_TMP_DIR, runId);
  const dataDir = path.join(runDir, 'data');
  const pkiDir = path.join(runDir, 'pki');

  if (options.cleanExisting && fs.existsSync(runDir)) {
    fs.rmSync(runDir, { recursive: true, force: true });
  }

  fs.mkdirSync(runDir, { recursive: true, mode: 0o700 });
  fs.chmodSync(runDir, 0o700);
  fs.mkdirSync(dataDir, { recursive: true, mode: 0o700 });
  fs.chmodSync(dataDir, 0o700);
  assertNoSymlinksOnPath(runDir);
  await createIsolatedSchema(baseDatabaseUrl, dbSchema);

  const hasWebDist = fs.existsSync(path.join(WEB_ROOT, 'dist', 'index.html'));
  const embeddedWaygated = await isBinaryEmbedweb(binPath);
  const needsStaticProxy = Boolean(options.unreachableApi) || (!embeddedWaygated && hasWebDist);
  const needsViteDev = !embeddedWaygated && !hasWebDist;
  const withFrontendProxy =
    options.withVite === true
      ? !embeddedWaygated || Boolean(options.unreachableApi)
      : needsStaticProxy || needsViteDev;
  const withReverseTunnel = options.withReverseTunnel ?? false;
  const withExamplePlugins = options.withExamplePlugins ?? false;
  const providersDir = withExamplePlugins ? path.join(runDir, 'providers.d') : undefined;
  const portCount = 5 + (withFrontendProxy ? 1 : 0) + (withReverseTunnel ? 1 : 0);
  const ports = await allocateDistinctPorts(portCount);
  const adminPort = ports[0]!;
  const subPort = ports[1]!;
  const agentPort = ports[2]!;
  const secondaryAgentPort = ports[3]!;
  const tertiaryAgentPort = ports[4]!;
  let nextPortIdx = 5;
  const vitePort = withFrontendProxy ? ports[nextPortIdx++]! : 0;
  const tunnelPort = withReverseTunnel ? ports[nextPortIdx++]! : undefined;
  const tunnelUrl = tunnelPort ? `tls://127.0.0.1:${tunnelPort}` : undefined;

  const adminUsername = options.adminUsername ?? DEFAULT_ADMIN_USERNAME;
  const adminPassword = options.adminPassword ?? DEFAULT_ADMIN_PASSWORD;
  const metricsIntervalSec = options.metricsIntervalSec ?? 5;
  const agentTimeoutSec = options.agentTimeoutSec ?? 5;
  const certNames = Array.from(
    new Set([...(options.certNames ?? DEFAULT_CERT_NAMES), 'mock-node-1', 'mock-node-2', 'mock-node-3']),
  );

  const adminApiUrl = `http://127.0.0.1:${adminPort}`;
  const subUrl = `http://127.0.0.1:${subPort}`;
  const baseURL = withFrontendProxy ? `http://127.0.0.1:${vitePort}` : adminApiUrl;

  const runtimeState: {
    waygatedBootstrapped: boolean;
    waygatedChild: ChildProcess | null;
    viteChild: ChildProcess | null;
    staticProxyServer: http.Server | null;
    unreachableStub: http.Server | null;
    unreachableMode: boolean;
    waygatedLog: string;
    viteLog: string;
  } = {
    waygatedBootstrapped: false,
    waygatedChild: null,
    viteChild: null,
    staticProxyServer: null,
    unreachableStub: null,
    unreachableMode: Boolean(options.unreachableApi),
    waygatedLog: '',
    viteLog: '',
  };

  const mockAgentServer = new MockAgentServer({
    pkiDir,
    certName: 'mock-node-1',
    port: agentPort,
    withControlServer: options.withAgentControlServer ?? false,
  });

  const secondaryMockAgentServer = new MockAgentServer({
    pkiDir,
    certName: 'mock-node-2',
    port: secondaryAgentPort,
    withControlServer: options.withAgentControlServer ?? false,
    initialOptions: {
      coreType: 'haproxy',
      coreVersion: '3.0.8',
      role: 'relay',
      hostname: 'mock-node-2.example.com',
    },
  });

  const tertiaryMockAgentServer = new MockAgentServer({
    pkiDir,
    certName: 'mock-node-3',
    port: tertiaryAgentPort,
    withControlServer: options.withAgentControlServer ?? false,
    initialOptions: {
      coreType: 'xray',
      role: 'exit',
      hostname: 'mock-node-3.example.com',
    },
  });

  const additionalMockAgents: MockAgentServer[] = [];

  const bootstrapWaygatedStorage = async (): Promise<void> => {
    if (runtimeState.waygatedBootstrapped) return;
    const baseEnv = buildWaygatedEnv({
      WAYGATE_DATA_DIR: dataDir,
      WAYGATE_PKI_DIR: pkiDir,
      WAYGATE_DATABASE_URL: databaseUrl,
      WAYGATE_DB_MAX_CONNS: '4',
      WAYGATE_DB_MIN_CONNS: '0',
    });

    const cachedPki = await ensureCachedPkiDir(binPath);
    fs.cpSync(cachedPki, pkiDir, { recursive: true });
    enforcePkiPermissions(pkiDir);

    const defaultSet = new Set<string>(DEFAULT_CERT_NAMES);
    for (const certName of certNames) {
      if (defaultSet.has(certName)) continue;
      await runWaygatedCli(
        binPath,
        ['pki', 'issue-node', '--pki-dir', pkiDir, '--name', certName, '--ip', '127.0.0.1'],
        baseEnv,
      );
    }

    await runWaygatedCli(
      binPath,
      ['admin', 'init', '--username', adminUsername, '--password-stdin'],
      baseEnv,
      `${adminPassword}\n`,
    );

    await Promise.all([
      mockAgentServer.start(),
      secondaryMockAgentServer.start(),
      tertiaryMockAgentServer.start(),
    ]);

    if (providersDir) {
      const exampleBin = await ensureExampleProviderBinary();
      fs.mkdirSync(providersDir, { recursive: true, mode: 0o750 });
      fs.chmodSync(providersDir, 0o750);
      const vmPluginPath = path.join(providersDir, 'example-vm');
      fs.copyFileSync(exampleBin, vmPluginPath);
      fs.chmodSync(vmPluginPath, 0o750);
      await runWaygatedCli(vmPluginPath, [], process.env, '{"protocol_version":1,"action":"manifest"}\n');
    }

    runtimeState.waygatedBootstrapped = true;
  };

  const spawnWaygatedServe = async (): Promise<void> => {
    await bootstrapWaygatedStorage();

    const serveEnv = buildWaygatedEnv({
      WAYGATE_DATA_DIR: dataDir,
      WAYGATE_PKI_DIR: pkiDir,
      WAYGATE_DATABASE_URL: databaseUrl,
      WAYGATE_DB_MAX_CONNS: '4',
      WAYGATE_DB_MIN_CONNS: '0',
      WAYGATE_ADMIN_LISTEN: `127.0.0.1:${adminPort}`,
      WAYGATE_SUB_LISTEN: `127.0.0.1:${subPort}`,
      WAYGATE_SECURE_COOKIES: 'never',
      WAYGATE_METRICS_INTERVAL_SEC: String(metricsIntervalSec),
      WAYGATE_AGENT_TIMEOUT_SEC: String(agentTimeoutSec),
      WAYGATE_PROBE_URL: RFC_PROBE_URL,
      ...(options.providersDir || providersDir
        ? { WAYGATE_PROVIDERS_DIR: options.providersDir ?? providersDir }
        : {}),
      ...(options.allowUnsafeRawConfig ? { WAYGATE_ALLOW_UNSAFE_RAW_CONFIG: 'true' } : {}),
      ...(tunnelPort && tunnelUrl
        ? {
            WAYGATE_AGENT_TUNNEL_LISTEN: `127.0.0.1:${tunnelPort}`,
            WAYGATE_AGENT_TUNNEL_PUBLIC_URL: tunnelUrl,
          }
        : {}),
    });

    runtimeState.waygatedLog = '';
    const child = spawn(binPath, ['serve'], {
      cwd: REPO_ROOT,
      env: serveEnv,
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    child.stdout.on('data', (chunk: Buffer) => {
      runtimeState.waygatedLog = appendBoundedLog(runtimeState.waygatedLog, chunk);
    });
    child.stderr.on('data', (chunk: Buffer) => {
      runtimeState.waygatedLog = appendBoundedLog(runtimeState.waygatedLog, chunk);
    });
    runtimeState.waygatedChild = child;

    await waitForHttpStatus(
      `${adminApiUrl}/api/v1/health`,
      200,
      15_000,
      (body) => {
        try {
          const parsed = JSON.parse(body) as { status?: unknown };
          return parsed.status === 'ok';
        } catch {
          return false;
        }
      },
      () => {
        if (child.exitCode !== null) {
          const tail = runtimeState.waygatedLog.trim();
          return `waygated exited with code ${child.exitCode}${tail ? `\n${tail}` : ''}`;
        }
        if (child.signalCode !== null) {
          const tail = runtimeState.waygatedLog.trim();
          return `waygated exited with signal ${child.signalCode}${tail ? `\n${tail}` : ''}`;
        }
        return null;
      },
    );
  };

  const startUnreachableStub = async (): Promise<void> => {
    if (runtimeState.unreachableStub) return;
    const srv = http.createServer((_req, res) => {
      const payload = JSON.stringify({
        code: 'service_unavailable',
        error: 'control plane unreachable',
      });
      res.writeHead(503, {
        'Content-Type': 'application/json; charset=utf-8',
        'Content-Length': Buffer.byteLength(payload, 'utf8'),
      });
      res.end(payload);
    });
    await new Promise<void>((resolve, reject) => {
      srv.once('error', reject);
      srv.listen(adminPort, '127.0.0.1', () => {
        srv.off('error', reject);
        resolve();
      });
    });
    runtimeState.unreachableStub = srv;
  };

  const stopUnreachableStub = async (): Promise<void> => {
    if (!runtimeState.unreachableStub) return;
    const srv = runtimeState.unreachableStub;
    runtimeState.unreachableStub = null;
    srv.closeAllConnections?.();
    await new Promise<void>((resolve) => {
      srv.close(() => resolve());
    });
  };

  const spawnFrontendProxy = async (): Promise<void> => {
    if (!withFrontendProxy) return;
    if (hasWebDist) {
      runtimeState.staticProxyServer = await startStaticSpaProxy(
        path.join(WEB_ROOT, 'dist'),
        adminPort,
        vitePort,
      );
      return;
    }
    const viteBin = path.join(WEB_ROOT, 'node_modules', '.bin', 'vite');
    const args = ['--host', '127.0.0.1', '--port', String(vitePort), '--strictPort', '--bypass-lock'];

    runtimeState.viteLog = '';
    const child = spawn(viteBin, args, {
      cwd: WEB_ROOT,
      env: {
        ...process.env,
        WAYGATE_API_URL: adminApiUrl,
      },
      stdio: ['ignore', 'pipe', 'pipe'],
    });
    child.stdout.on('data', (chunk: Buffer) => {
      runtimeState.viteLog = appendBoundedLog(runtimeState.viteLog, chunk);
    });
    child.stderr.on('data', (chunk: Buffer) => {
      runtimeState.viteLog = appendBoundedLog(runtimeState.viteLog, chunk);
    });
    runtimeState.viteChild = child;

    await waitForHttpStatus(`${baseURL}/`, 200, 20_000, undefined, () =>
      child.exitCode !== null ? `vite exited with code ${child.exitCode}` : null,
    );
    if (!runtimeState.unreachableMode) {
      await waitForHttpStatus(`${baseURL}/api/v1/health`, 200, 10_000);
    }
  };

  const stopStaticProxy = async (): Promise<void> => {
    if (!runtimeState.staticProxyServer) return;
    const srv = runtimeState.staticProxyServer;
    runtimeState.staticProxyServer = null;
    srv.closeAllConnections?.();
    await new Promise<void>((resolve) => {
      srv.close(() => resolve());
    });
  };

  try {
    if (runtimeState.unreachableMode) {
      await startUnreachableStub();
    } else {
      await spawnWaygatedServe();
    }
    await spawnFrontendProxy();
  } catch (err) {
    await stopStaticProxy();
    await terminateChildProcess(runtimeState.viteChild);
    await terminateChildProcess(runtimeState.waygatedChild);
    await stopUnreachableStub();
    for (const extraAgent of additionalMockAgents.splice(0).reverse()) {
      await extraAgent.stop();
    }
    await tertiaryMockAgentServer.stop();
    await secondaryMockAgentServer.stop();
    await mockAgentServer.stop();
    await dropIsolatedSchema(baseDatabaseUrl, dbSchema).catch(() => undefined);
    if (!options.keepRunDirOnStop) {
      fs.rmSync(runDir, { recursive: true, force: true });
    }
    throw new Error(
      `Failed to start E2E harness (${err instanceof Error ? err.message : String(err)})\n--- waygated log ---\n${runtimeState.waygatedLog}\n--- vite log ---\n${runtimeState.viteLog}`,
    );
  }

  const metadata: RuntimeMetadata = {
    runId,
    runDir,
    dataDir,
    pkiDir,
    dbSchema,
    baseURL,
    adminApiUrl,
    subUrl,
    adminPort,
    subPort,
    tunnelPort,
    tunnelUrl,
    vitePort,
    agentPort,
    agentAddr: `127.0.0.1:${agentPort}`,
    secondaryAgentPort,
    secondaryAgentAddr: `127.0.0.1:${secondaryAgentPort}`,
    tertiaryAgentPort,
    tertiaryAgentAddr: `127.0.0.1:${tertiaryAgentPort}`,
    mockAgentControlUrl: mockAgentServer.controlUrl,
    secondaryMockAgentControlUrl: secondaryMockAgentServer.controlUrl,
    tertiaryMockAgentControlUrl: tertiaryMockAgentServer.controlUrl,
    adminUsername,
    adminPassword,
    waygatedPid: runtimeState.waygatedChild?.pid,
    vitePid: runtimeState.viteChild?.pid,
  };

  const setUnreachableApi = async (unreachable: boolean): Promise<void> => {
    if (unreachable === runtimeState.unreachableMode) return;
    if (unreachable) {
      await terminateChildProcess(runtimeState.waygatedChild);
      runtimeState.waygatedChild = null;
      await startUnreachableStub();
      runtimeState.unreachableMode = true;
    } else {
      await stopUnreachableStub();
      await spawnWaygatedServe();
      runtimeState.unreachableMode = false;
    }
  };

  const startAdditionalMockAgent = async (
    agentOptions: AdditionalMockAgentOptions = {},
  ): Promise<MockAgentServer> => {
    const certName = agentOptions.certName ?? 'mock-node-3';
    const caPath = path.join(pkiDir, 'ca.crt');
    if (!fs.existsSync(caPath)) {
      throw new Error('Cannot start additional mock agent before PKI is initialized');
    }
    const certPath = path.join(pkiDir, 'nodes', `${certName}.crt`);
    if (!fs.existsSync(certPath)) {
      await runWaygatedCli(
        binPath,
        ['pki', 'issue-node', '--pki-dir', pkiDir, '--name', certName, '--ip', '127.0.0.1'],
        {
          ...process.env,
          WAYGATE_DATA_DIR: dataDir,
          WAYGATE_PKI_DIR: pkiDir,
        },
      );
    }
    const [allocatedPort] =
      agentOptions.port !== undefined ? [agentOptions.port] : await allocateDistinctPorts(1);
    const agent = new MockAgentServer({
      pkiDir,
      certName,
      port: allocatedPort,
      withControlServer: agentOptions.withControlServer ?? options.withAgentControlServer ?? false,
      initialOptions: {
        hostname: `${certName}.example.com`,
        ...agentOptions.initialOptions,
      },
    });
    await agent.start();
    additionalMockAgents.push(agent);
    return agent;
  };

  return {
    get metadata(): RuntimeMetadata {
      return {
        ...metadata,
        agentPort: mockAgentServer.port || agentPort,
        agentAddr: `127.0.0.1:${mockAgentServer.port || agentPort}`,
        secondaryAgentPort: secondaryMockAgentServer.port || secondaryAgentPort,
        secondaryAgentAddr: `127.0.0.1:${secondaryMockAgentServer.port || secondaryAgentPort}`,
        tertiaryAgentPort: tertiaryMockAgentServer.port || tertiaryAgentPort,
        tertiaryAgentAddr: `127.0.0.1:${tertiaryMockAgentServer.port || tertiaryAgentPort}`,
        mockAgentControlUrl: mockAgentServer.controlUrl,
        secondaryMockAgentControlUrl: secondaryMockAgentServer.controlUrl,
        tertiaryMockAgentControlUrl: tertiaryMockAgentServer.controlUrl,
        waygatedPid: runtimeState.waygatedChild?.pid,
        vitePid: runtimeState.viteChild?.pid,
      };
    },
    baseURL,
    adminApiUrl,
    subUrl,
    get agentAddr(): string {
      return `127.0.0.1:${mockAgentServer.port || agentPort}`;
    },
    get secondaryAgentAddr(): string {
      return `127.0.0.1:${secondaryMockAgentServer.port || secondaryAgentPort}`;
    },
    get tertiaryAgentAddr(): string {
      return `127.0.0.1:${tertiaryMockAgentServer.port || tertiaryAgentPort}`;
    },
    adminCredentials: { username: adminUsername, password: adminPassword },
    pkiDir,
    dataDir,
    mockAgent: mockAgentServer,
    secondaryMockAgent: secondaryMockAgentServer,
    tertiaryMockAgent: tertiaryMockAgentServer,
    get isUnreachableMode(): boolean {
      return runtimeState.unreachableMode;
    },
    startAdditionalMockAgent,
    setUnreachableApi,
    async recoverFromUnreachable(): Promise<void> {
      await setUnreachableApi(false);
    },
    getLogs(): { waygated: string; vite: string } {
      return { waygated: runtimeState.waygatedLog, vite: runtimeState.viteLog };
    },
    async stop(): Promise<void> {
      await stopStaticProxy();
      await terminateChildProcess(runtimeState.viteChild);
      runtimeState.viteChild = null;
      await terminateChildProcess(runtimeState.waygatedChild);
      runtimeState.waygatedChild = null;
      await stopUnreachableStub();
      for (const extraAgent of additionalMockAgents.splice(0).reverse()) {
        await extraAgent.stop();
      }
      await tertiaryMockAgentServer.stop();
      await secondaryMockAgentServer.stop();
      await mockAgentServer.stop();
      await dropIsolatedSchema(baseDatabaseUrl, dbSchema).catch(() => undefined);
      if (!options.keepRunDirOnStop) {
        fs.rmSync(runDir, { recursive: true, force: true });
      }
    },
  };
}

export async function startIsolatedHarness(options: StartHarnessOptions = {}): Promise<HarnessInstance> {
  return startHarness({
    ...options,
    withAgentControlServer: options.withAgentControlServer ?? false,
  });
}

export function readSharedRuntimeMetadata(): RuntimeMetadata {
  const runtimeFile = process.env.WAYGATE_E2E_RUNTIME_FILE?.trim() || DEFAULT_RUNTIME_FILE_PATH;
  if (!fs.existsSync(runtimeFile)) {
    throw new Error(`Shared E2E runtime metadata not found at ${runtimeFile}`);
  }
  return JSON.parse(fs.readFileSync(runtimeFile, 'utf8')) as RuntimeMetadata;
}

export interface E2ETestFixtures {
  api: ApiTestClient;
  resetState: () => Promise<void>;
  startIsolated: (options?: StartHarnessOptions) => Promise<HarnessInstance>;
}

export interface E2EWorkerFixtures {
  harness: RuntimeMetadata;
  mockAgent: MockAgentHandle;
  secondaryMockAgent: MockAgentHandle;
  tertiaryMockAgent: MockAgentHandle;
  workerApi: ApiTestClient;
}

interface CachedWorkerSession {
  adminPort: number;
  adminApiUrl: string;
  baseURL: string;
  cookies: Array<{ name: string; value: string }>;
  csrfToken: string | null;
}

function getWorkerSessionFilePath(runDir: string): string {
  return path.join(runDir, 'worker-session.json');
}

function readCachedWorkerSession(metadata: RuntimeMetadata): CachedWorkerSession | null {
  const sessionFile = getWorkerSessionFilePath(metadata.runDir);
  if (!fs.existsSync(sessionFile)) {
    return null;
  }
  try {
    assertNoSymlinksOnPath(sessionFile);
    const parsed = JSON.parse(fs.readFileSync(sessionFile, 'utf8')) as Partial<CachedWorkerSession>;
    if (
      parsed.adminPort !== metadata.adminPort ||
      parsed.adminApiUrl !== metadata.adminApiUrl ||
      parsed.baseURL !== metadata.baseURL ||
      !Array.isArray(parsed.cookies) ||
      parsed.cookies.length === 0
    ) {
      return null;
    }
    const cookies = parsed.cookies.filter(
      (c): c is { name: string; value: string } =>
        typeof c === 'object' &&
        c !== null &&
        typeof c.name === 'string' &&
        c.name.length > 0 &&
        typeof c.value === 'string' &&
        c.value.length > 0,
    );
    if (cookies.length === 0) {
      return null;
    }
    return {
      adminPort: parsed.adminPort,
      adminApiUrl: parsed.adminApiUrl,
      baseURL: parsed.baseURL,
      cookies,
      csrfToken:
        typeof parsed.csrfToken === 'string' && parsed.csrfToken.length > 0 ? parsed.csrfToken : null,
    };
  } catch {
    return null;
  }
}

function writeCachedWorkerSession(metadata: RuntimeMetadata, client: ApiTestClient): void {
  if (!fs.existsSync(metadata.runDir)) {
    return;
  }
  assertNoSymlinksOnPath(metadata.runDir);
  const sessionFile = getWorkerSessionFilePath(metadata.runDir);
  const tmpFile = `${sessionFile}.${process.pid}.tmp`;
  const payload: CachedWorkerSession = {
    adminPort: metadata.adminPort,
    adminApiUrl: metadata.adminApiUrl,
    baseURL: metadata.baseURL,
    cookies: client.toPlaywrightCookies().map(({ name, value }) => ({ name, value })),
    csrfToken: client.getCsrfToken(),
  };
  fs.rmSync(tmpFile, { force: true });
  assertNoSymlinksOnPath(tmpFile);
  fs.writeFileSync(tmpFile, JSON.stringify(payload), {
    encoding: 'utf8',
    mode: 0o600,
    flag: 'wx',
  });
  fs.chmodSync(tmpFile, 0o600);
  fs.renameSync(tmpFile, sessionFile);
}

export interface ContextApiTracker {
  waitForDrain: (timeoutMs?: number) => Promise<void>;
  getInFlightCount: () => number;
  dispose: () => void;
}

const contextTrackers = new WeakMap<BrowserContext, ContextApiTracker>();

function isTrackedApiRequest(req: Request): boolean {
  const url = req.url();
  return url.includes('/api/v1/') && !url.includes('/api/v1/events/stream');
}

export function trackContextApiRequests(context: BrowserContext): ContextApiTracker {
  const existing = contextTrackers.get(context);
  if (existing) {
    return existing;
  }

  const inFlight = new Set<Request>();
  let lastActivityAt = 0;

  const onRequest = (req: Request): void => {
    if (isTrackedApiRequest(req)) {
      inFlight.add(req);
      lastActivityAt = Date.now();
    }
  };

  const onDone = (req: Request): void => {
    if (inFlight.delete(req)) {
      lastActivityAt = Date.now();
    }
  };

  context.on('request', onRequest);
  context.on('requestfinished', onDone);
  context.on('requestfailed', onDone);

  const tracker: ContextApiTracker = {
    async waitForDrain(timeoutMs = 5_000): Promise<void> {
      const deadline = Date.now() + timeoutMs;
      const settleMs = 60;
      while (Date.now() < deadline) {
        if (inFlight.size === 0 && (lastActivityAt === 0 || Date.now() - lastActivityAt >= settleMs)) {
          return;
        }
        await new Promise((resolve) => setTimeout(resolve, 25));
      }
    },
    getInFlightCount(): number {
      return inFlight.size;
    },
    dispose(): void {
      context.off('request', onRequest);
      context.off('requestfinished', onDone);
      context.off('requestfailed', onDone);
      inFlight.clear();
      contextTrackers.delete(context);
    },
  };

  contextTrackers.set(context, tracker);
  return tracker;
}

async function drainSinglePage(
  page: Page,
  rawGoto: Page['goto'],
  tracker: ContextApiTracker,
  navigateToBlank: boolean,
): Promise<void> {
  if (page.isClosed()) {
    return;
  }
  await tracker.waitForDrain(5_000);
  if (navigateToBlank && !page.isClosed() && page.url() !== 'about:blank') {
    await rawGoto('about:blank', { waitUntil: 'domcontentloaded', timeout: 3_000 }).catch(() => undefined);
    await tracker.waitForDrain(2_000);
  }
}

export async function drainAndCloseContext(
  context: BrowserContext,
  tracker?: ContextApiTracker,
  navigateToBlank = true,
): Promise<void> {
  const activeTracker = tracker ?? contextTrackers.get(context);
  try {
    if (activeTracker) {
      await activeTracker.waitForDrain(5_000);
    }
    if (navigateToBlank) {
      for (const p of context.pages()) {
        if (!p.isClosed() && p.url() !== 'about:blank') {
          await p
            .goto('about:blank', { waitUntil: 'domcontentloaded', timeout: 3_000 })
            .catch(() => undefined);
        }
      }
      if (activeTracker) {
        await activeTracker.waitForDrain(2_000);
      }
    }
  } finally {
    activeTracker?.dispose();
    await context.close();
  }
}

async function isOrphanedChainConflict(api: ApiTestClient, err: unknown): Promise<boolean> {
  if (!(err instanceof ApiTestError) || err.status !== 409 || err.code !== 'conflict') {
    return false;
  }
  if (!err.error.includes('cannot delete') || !err.error.includes('chain')) {
    return false;
  }
  try {
    const chains = await api.get<{ items: unknown[] }>('/api/v1/chains');
    return Array.isArray(chains.items) && chains.items.length === 0;
  } catch {
    return false;
  }
}

async function recycleSharedWaygated(
  workerApi: ApiTestClient,
  api: ApiTestClient,
  agents: MockAgentHandle[],
): Promise<void> {
  const metadata = readSharedRuntimeMetadata();
  if (!metadata.runId.startsWith('e2e-shared')) {
    throw new Error(`Refusing shared recycle for unexpected runId: ${metadata.runId}`);
  }

  console.warn(
    `[e2e-harness] Detected orphaned chain_hops 409 on shared waygated (pid=${metadata.waygatedPid ?? 'unknown'}); recycling shared DB & waygated process cleanly.`,
  );

  await terminatePid(metadata.waygatedPid);

  const baseDatabaseUrl = getTestDatabaseUrl();
  const databaseUrl = withSearchPath(baseDatabaseUrl, metadata.dbSchema);
  await recreateIsolatedSchema(baseDatabaseUrl, metadata.dbSchema);

  fs.rmSync(metadata.dataDir, { recursive: true, force: true });
  fs.mkdirSync(metadata.dataDir, { recursive: true, mode: 0o700 });
  fs.chmodSync(metadata.dataDir, 0o700);
  assertNoSymlinksOnPath(metadata.dataDir);

  const binPath = await ensureWaygatedBinary();
  await runWaygatedCli(
    binPath,
    ['admin', 'init', '--username', metadata.adminUsername, '--password-stdin'],
    buildWaygatedEnv({
      WAYGATE_DATA_DIR: metadata.dataDir,
      WAYGATE_PKI_DIR: metadata.pkiDir,
      WAYGATE_DATABASE_URL: databaseUrl,
      WAYGATE_DB_MAX_CONNS: '4',
      WAYGATE_DB_MIN_CONNS: '0',
    }),
    `${metadata.adminPassword}\n`,
  );

  const child = spawn(binPath, ['serve'], {
    cwd: REPO_ROOT,
    detached: true,
    stdio: 'ignore',
    env: buildWaygatedEnv({
      WAYGATE_DATA_DIR: metadata.dataDir,
      WAYGATE_PKI_DIR: metadata.pkiDir,
      WAYGATE_DATABASE_URL: databaseUrl,
      WAYGATE_DB_MAX_CONNS: '4',
      WAYGATE_DB_MIN_CONNS: '0',
      WAYGATE_ADMIN_LISTEN: `127.0.0.1:${metadata.adminPort}`,
      WAYGATE_SUB_LISTEN: `127.0.0.1:${metadata.subPort}`,
      WAYGATE_SECURE_COOKIES: 'never',
      WAYGATE_METRICS_INTERVAL_SEC: '5',
      WAYGATE_AGENT_TIMEOUT_SEC: '5',
      WAYGATE_PROBE_URL: RFC_PROBE_URL,
    }),
  });
  child.unref();

  await waitForHttpStatus(
    `${metadata.adminApiUrl}/api/v1/health`,
    200,
    15_000,
    (body) => {
      try {
        const parsed = JSON.parse(body) as { status?: unknown };
        return parsed.status === 'ok';
      } catch {
        return false;
      }
    },
    () => {
      if (child.exitCode !== null) {
        return `recycled waygated exited with code ${child.exitCode}`;
      }
      return null;
    },
  );
  await waitForHttpStatus(`${metadata.baseURL}/api/v1/health`, 200, 10_000);

  const runtimeFile = process.env.WAYGATE_E2E_RUNTIME_FILE?.trim() || DEFAULT_RUNTIME_FILE_PATH;
  const updatedMetadata: RuntimeMetadata = {
    ...metadata,
    waygatedPid: child.pid,
  };
  const tmpRuntime = `${runtimeFile}.${process.pid}.tmp`;
  fs.rmSync(tmpRuntime, { force: true });
  assertNoSymlinksOnPath(tmpRuntime);
  fs.writeFileSync(tmpRuntime, `${JSON.stringify(updatedMetadata, null, 2)}\n`, {
    encoding: 'utf8',
    mode: 0o600,
    flag: 'wx',
  });
  fs.chmodSync(tmpRuntime, 0o600);
  fs.renameSync(tmpRuntime, runtimeFile);

  workerApi.clearAuth();
  await loginViaAPI(workerApi, metadata.adminUsername, metadata.adminPassword);
  writeCachedWorkerSession(metadata, workerApi);

  api.clearAuth();
  api.setCookies(workerApi.toPlaywrightCookies().map(({ name, value }) => ({ name, value })));
  api.setCsrfToken(workerApi.getCsrfToken());

  for (const agent of agents) {
    await agent.reset();
  }
}

export const test = base.extend<E2ETestFixtures, E2EWorkerFixtures>({
  harness: [
    // eslint-disable-next-line no-empty-pattern
    async ({}, provide) => {
      const metadata = readSharedRuntimeMetadata();
      await provide(metadata);
    },
    { scope: 'worker' },
  ],
  mockAgent: [
    async ({ harness }, provide) => {
      if (!harness.mockAgentControlUrl) {
        throw new Error('Shared runtime missing mockAgentControlUrl');
      }
      const client = createMockAgentClient(harness.mockAgentControlUrl, harness.agentPort);
      await provide(client);
    },
    { scope: 'worker' },
  ],
  secondaryMockAgent: [
    async ({ harness }, provide) => {
      if (!harness.secondaryMockAgentControlUrl) {
        throw new Error('Shared runtime missing secondaryMockAgentControlUrl');
      }
      const client = createMockAgentClient(harness.secondaryMockAgentControlUrl, harness.secondaryAgentPort);
      await provide(client);
    },
    { scope: 'worker' },
  ],
  tertiaryMockAgent: [
    async ({ harness }, provide) => {
      if (!harness.tertiaryMockAgentControlUrl) {
        throw new Error('Shared runtime missing tertiaryMockAgentControlUrl');
      }
      const client = createMockAgentClient(harness.tertiaryMockAgentControlUrl, harness.tertiaryAgentPort);
      await provide(client);
    },
    { scope: 'worker' },
  ],
  workerApi: [
    async ({ harness }, provide) => {
      const client = new ApiTestClient(harness.baseURL);
      const cached = readCachedWorkerSession(harness);
      let authenticated = false;

      if (cached) {
        client.setCookies(cached.cookies);
        client.setCsrfToken(cached.csrfToken);
        try {
          const me = await client.get<{ csrf_token?: string }>('/api/v1/auth/me');
          if (me.csrf_token) {
            client.setCsrfToken(me.csrf_token);
          }
          authenticated = true;
        } catch {
          client.clearAuth();
        }
      }

      if (!authenticated) {
        await loginViaAPI(client, harness.adminUsername, harness.adminPassword);
        writeCachedWorkerSession(harness, client);
      }

      await provide(client);
    },
    { scope: 'worker' },
  ],
  context: async ({ context }, provide, testInfo) => {
    const tracker = trackContextApiRequests(context);
    try {
      await provide(context);
    } finally {
      const testPassed = testInfo.status === testInfo.expectedStatus;
      try {
        await tracker.waitForDrain(5_000);
        if (testPassed) {
          for (const p of context.pages()) {
            if (!p.isClosed() && p.url() !== 'about:blank') {
              await p
                .goto('about:blank', { waitUntil: 'domcontentloaded', timeout: 3_000 })
                .catch(() => undefined);
            }
          }
          await tracker.waitForDrain(2_000);
        }
      } finally {
        tracker.dispose();
      }
    }
  },
  page: async ({ page, context }, provide, testInfo) => {
    const tracker = trackContextApiRequests(context);
    const rawGoto = page.goto.bind(page);
    const rawReload = page.reload.bind(page);
    page.goto = async (url, options) => {
      if (!page.isClosed() && page.url() !== 'about:blank' && page.url() !== '') {
        await tracker.waitForDrain(3_000);
      }
      return rawGoto(url, options);
    };
    page.reload = async (options) => {
      if (!page.isClosed() && page.url() !== 'about:blank' && page.url() !== '') {
        await tracker.waitForDrain(3_000);
      }
      return rawReload(options);
    };
    try {
      await provide(page);
    } finally {
      const testPassed = testInfo.status === testInfo.expectedStatus;
      await drainSinglePage(page, rawGoto, tracker, testPassed);
    }
  },
  api: async ({ workerApi }, provide) => {
    const client = workerApi.cloneSession();
    const me = await client.get<{ csrf_token: string }>('/api/v1/auth/me');
    client.setCsrfToken(me.csrf_token);
    await provide(client);
  },
  resetState: async ({ api, workerApi, mockAgent, secondaryMockAgent, tertiaryMockAgent }, provide) => {
    await provide(async () => {
      const agents = [mockAgent, secondaryMockAgent, tertiaryMockAgent];
      try {
        await resetTestState(api, agents);
      } catch (err) {
        if (await isOrphanedChainConflict(api, err)) {
          await recycleSharedWaygated(workerApi, api, agents);
          return;
        }
        throw err;
      }
    });
  },
  // eslint-disable-next-line no-empty-pattern
  startIsolated: async ({}, provide) => {
    const created: HarnessInstance[] = [];
    await provide(async (options?: StartHarnessOptions) => {
      const instance = await startIsolatedHarness(options);
      created.push(instance);
      return instance;
    });
    for (const instance of created.reverse()) {
      await instance.stop();
    }
  },
});

export {
  ApiTestClient,
  apiSeed,
  confirmStepUpDialog,
  dismissAllToasts,
  expect,
  expectToast,
  generateInvalidTotpCode,
  loginViaAPI,
  loginViaUI,
  resetRuntimeSettings,
  resetTestState,
  stepUpViaAPI,
  waitForSafeTotpWindow,
};
