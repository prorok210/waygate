import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import type { IncomingMessage } from "node:http";
import https from "node:https";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { test as base, expect, type ConsoleMessage, type Page } from "@playwright/test";

export interface WaygateInstance {
  adminBaseUrl: string;
  subBaseUrl: string;
  adminPort: number;
  subPort: number;
  adminUsername: string;
  adminPassword: string;
  configPath: string;
  pkiDir: string;
  binPath: string;
  stop: () => Promise<void>;
}

export interface StartWaygatedOptions {
  withExamplePlugin?: boolean;
}

export interface MockAgentPeerOptions {
  nodeName: string;
  upstreamProbeResult?: {
    ok: boolean;
    rtt_ms?: number;
    egress_ip?: string;
    status_code?: number;
    error?: string;
  };
  transitProbeResult?: {
    ok: boolean;
    rtt_ms?: number;
    error?: string;
  };
}

export interface MockAgentPeer {
  addr: string;
  port: number;
  requests: Array<{ method: string; path: string; body: unknown }>;
  stop: () => Promise<void>;
}

export type ConsoleErrorMatcher =
  ((msg: ConsoleMessage) => boolean) | { status: number; urlIncludes?: string };

const expectedConsoleMatchers = new WeakMap<Page, Array<(msg: ConsoleMessage) => boolean>>();
const instanceCleanupHooks = new WeakMap<WaygateInstance, Set<() => Promise<void>>>();

export function allowExpectedConsoleError(page: Page, matcher: ConsoleErrorMatcher): void {
  const list = expectedConsoleMatchers.get(page) ?? [];
  if (typeof matcher === "function") {
    list.push(matcher);
  } else {
    const statusRe = new RegExp(`\\bstatus of ${matcher.status}\\b`);
    list.push((msg) => {
      const textMatch = statusRe.test(msg.text());
      const urlMatch =
        !matcher.urlIncludes || msg.location().url.includes(matcher.urlIncludes);
      return textMatch && urlMatch;
    });
  }
  expectedConsoleMatchers.set(page, list);
}

const ADMIN_USERNAME = "admin";
const ADMIN_PASSWORD = "waygate-e2e-admin-pass-1";
const HEALTH_TIMEOUT_MS = 12_000;

function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.unref();
    srv.on("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const address = srv.address();
      if (!address || typeof address === "string") {
        srv.close(() => reject(new Error("Failed to resolve ephemeral port")));
        return;
      }
      const { port } = address;
      srv.close((closeErr) => {
        if (closeErr) {
          reject(closeErr);
          return;
        }
        resolve(port);
      });
    });
  });
}

async function allocateTwoPorts(): Promise<{ adminPort: number; subPort: number }> {
  const adminPort = await getFreePort();
  let subPort = await getFreePort();
  while (subPort === adminPort) {
    subPort = await getFreePort();
  }
  return { adminPort, subPort };
}

function runWaygatedCli(binPath: string, args: string[], stdinInput?: string): void {
  const res = spawnSync(binPath, args, {
    input: stdinInput,
    encoding: "utf8"
  });
  if (res.status !== 0) {
    throw new Error(
      `waygated ${args.join(" ")} failed (status=${String(res.status)}):\nstdout: ${res.stdout}\nstderr: ${res.stderr}`
    );
  }
}

async function waitForHealth(
  adminBaseUrl: string,
  proc: ChildProcess,
  logs: string[]
): Promise<void> {
  const deadline = Date.now() + HEALTH_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) {
      throw new Error(
        `waygated exited prematurely with code ${String(proc.exitCode)}:\n${logs.join("")}`
      );
    }
    try {
      const resp = await fetch(`${adminBaseUrl}/api/v1/health`);
      if (resp.status === 200) {
        return;
      }
    } catch {
      // Server still starting up.
    }
    await new Promise((r) => setTimeout(r, 75));
  }
  throw new Error(`Timed out waiting for ${adminBaseUrl}/api/v1/health:\n${logs.join("")}`);
}

async function stopProcess(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null) {
    return;
  }
  await new Promise<void>((resolve) => {
    const timer = setTimeout(() => {
      if (proc.exitCode === null) {
        proc.kill("SIGKILL");
      }
      resolve();
    }, 5_000);
    proc.once("exit", () => {
      clearTimeout(timer);
      resolve();
    });
    proc.kill("SIGTERM");
  });
}

export async function startWaygatedInstance(
  opts: StartWaygatedOptions = {}
): Promise<WaygateInstance> {
  const binPath = path.resolve(import.meta.dirname, "../../bin/waygated");
  if (!fs.existsSync(binPath)) {
    throw new Error(`Missing built binary at ${binPath}. Run 'make build' first.`);
  }

  const rawTmp = fs.mkdtempSync(path.join(os.tmpdir(), "waygate-e2e-"));
  const rootDir = fs.realpathSync(rawTmp);
  fs.chmodSync(rootDir, 0o700);

  let proc: ChildProcess | null = null;
  try {
    const dataDir = path.join(rootDir, "data");
    const pkiDir = path.join(rootDir, "pki");
    fs.mkdirSync(dataDir, { mode: 0o700 });
    fs.chmodSync(dataDir, 0o700);
    fs.mkdirSync(pkiDir, { mode: 0o700 });
    fs.chmodSync(pkiDir, 0o700);

    let providersDir = "";
    if (opts.withExamplePlugin) {
      providersDir = path.join(rootDir, "providers.d");
      fs.mkdirSync(providersDir, { mode: 0o700 });
      fs.chmodSync(providersDir, 0o700);

      const repoRoot = path.resolve(import.meta.dirname, "../..");
      const pluginBinPath = path.join(providersDir, "example-vm");
      const buildRes = spawnSync(
        "go",
        ["build", "-o", pluginBinPath, "./cmd/waygate-provider-example"],
        {
          cwd: repoRoot,
          encoding: "utf8"
        }
      );
      if (buildRes.status !== 0) {
        throw new Error(
          `Failed to build waygate-provider-example (status=${String(buildRes.status)}):\nstdout: ${buildRes.stdout}\nstderr: ${buildRes.stderr}`
        );
      }
      fs.chmodSync(pluginBinPath, 0o755);
    }

    const { adminPort, subPort } = await allocateTwoPorts();
    const configPath = path.join(rootDir, "waygated.json");
    const configPayload = {
      data_dir: dataDir,
      db_path: path.join(dataDir, "waygate.db"),
      master_key_path: path.join(dataDir, "master.key"),
      pki_dir: pkiDir,
      ...(providersDir ? { providers_dir: providersDir } : {}),
      admin_listen: `127.0.0.1:${adminPort}`,
      sub_listen: `127.0.0.1:${subPort}`,
      sub_base_url: "https://sub.example.com",
      sub_prefix: "sub",
      profile_title: "Waygate",
      profile_update_hours: 12,
      secure_cookies: "never"
    };
    fs.writeFileSync(configPath, `${JSON.stringify(configPayload, null, 2)}\n`, {
      mode: 0o600
    });
    fs.chmodSync(configPath, 0o600);

    runWaygatedCli(binPath, ["pki", "init", "--config", configPath]);
    runWaygatedCli(
      binPath,
      [
        "admin",
        "init",
        "--config",
        configPath,
        "--username",
        ADMIN_USERNAME,
        "--password-stdin"
      ],
      `${ADMIN_PASSWORD}\n`
    );

    const logs: string[] = [];
    const child = spawn(binPath, ["serve", "--config", configPath], {
      stdio: ["ignore", "pipe", "pipe"]
    });
    proc = child;
    child.stdout.on("data", (chunk: Buffer) => {
      logs.push(chunk.toString("utf8"));
      if (logs.length > 200) {
        logs.shift();
      }
    });
    child.stderr.on("data", (chunk: Buffer) => {
      logs.push(chunk.toString("utf8"));
      if (logs.length > 200) {
        logs.shift();
      }
    });

    const adminBaseUrl = `http://127.0.0.1:${adminPort}`;
    const subBaseUrl = `http://127.0.0.1:${subPort}`;
    await waitForHealth(adminBaseUrl, child, logs);

    const cleanupHooks = new Set<() => Promise<void>>();
    const instance: WaygateInstance = {
      adminBaseUrl,
      subBaseUrl,
      adminPort,
      subPort,
      adminUsername: ADMIN_USERNAME,
      adminPassword: ADMIN_PASSWORD,
      configPath,
      pkiDir,
      binPath,
      stop: async () => {
        try {
          for (const hook of [...cleanupHooks]) {
            await hook().catch(() => undefined);
          }
          await stopProcess(child);
        } finally {
          fs.rmSync(rootDir, { recursive: true, force: true });
        }
      }
    };
    instanceCleanupHooks.set(instance, cleanupHooks);
    return instance;
  } catch (err) {
    if (proc) {
      await stopProcess(proc);
    }
    fs.rmSync(rootDir, { recursive: true, force: true });
    throw err;
  }
}

function readJsonBody(req: IncomingMessage): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    req.on("data", (chunk: Buffer) => chunks.push(chunk));
    req.on("end", () => {
      const raw = Buffer.concat(chunks).toString("utf8").trim();
      if (!raw) {
        resolve({});
        return;
      }
      try {
        resolve(JSON.parse(raw));
      } catch (err) {
        reject(err instanceof Error ? err : new Error(String(err)));
      }
    });
    req.on("error", (err) => {
      reject(err instanceof Error ? err : new Error(String(err)));
    });
  });
}

export async function startMockAgentPeer(
  waygate: WaygateInstance,
  opts: MockAgentPeerOptions
): Promise<MockAgentPeer> {
  const rawTmp = fs.mkdtempSync(path.join(os.tmpdir(), "waygate-e2e-agent-"));
  const certDir = fs.realpathSync(rawTmp);
  fs.chmodSync(certDir, 0o700);

  const requests: Array<{ method: string; path: string; body: unknown }> = [];
  let server: https.Server | null = null;
  let stopped = false;

  try {
    runWaygatedCli(waygate.binPath, [
      "pki",
      "issue-node",
      "--config",
      waygate.configPath,
      "--name",
      opts.nodeName,
      "--ip",
      "127.0.0.1",
      "--out-dir",
      certDir
    ]);

    const ca = fs.readFileSync(path.join(waygate.pkiDir, "ca.crt"));
    const cert = fs.readFileSync(path.join(certDir, `${opts.nodeName}.crt`));
    const key = fs.readFileSync(path.join(certDir, `${opts.nodeName}.key`));

    server = https.createServer(
      {
        ca,
        cert,
        key,
        minVersion: "TLSv1.3",
        requestCert: true,
        rejectUnauthorized: true
      },
      (req, res) => {
        void (async () => {
          const reqPath = new URL(req.url ?? "/", "https://127.0.0.1").pathname;
          const method = (req.method ?? "GET").toUpperCase();
          let body: unknown = {};
          try {
            body = await readJsonBody(req);
          } catch {
            res.writeHead(400, { "Content-Type": "application/json" });
            res.end(JSON.stringify({ code: "bad_request", error: "invalid json" }));
            return;
          }
          requests.push({ method, path: reqPath, body });

          res.setHeader("Content-Type", "application/json");
          if (method === "PUT" && reqPath === "/agent/v1/xray/config") {
            const payload = (body && typeof body === "object" ? body : {}) as {
              expected_hash?: string;
            };
            res.writeHead(200);
            res.end(
              JSON.stringify({
                applied: true,
                config_hash: payload.expected_hash ?? "",
                xray_version: "1.8.24"
              })
            );
            return;
          }
          if (method === "POST" && reqPath === "/agent/v1/xray/users/sync") {
            const payload = (body && typeof body === "object" ? body : {}) as {
              inbounds?: Array<{ users?: unknown[] }>;
            };
            const added = Array.isArray(payload.inbounds)
              ? payload.inbounds.reduce(
                  (acc, inb) => acc + (Array.isArray(inb.users) ? inb.users.length : 0),
                  0
                )
              : 0;
            res.writeHead(200);
            res.end(
              JSON.stringify({
                added,
                removed: 0,
                unchanged: 0
              })
            );
            return;
          }
          if (method === "POST" && reqPath === "/agent/v1/probe/upstream") {
            const result = opts.upstreamProbeResult ?? {
              ok: true,
              rtt_ms: 14,
              egress_ip: "203.0.113.55",
              status_code: 204
            };
            res.writeHead(200);
            res.end(JSON.stringify(result));
            return;
          }
          if (method === "POST" && reqPath === "/agent/v1/probe/transit") {
            const result = opts.transitProbeResult ?? {
              ok: true,
              rtt_ms: 8
            };
            res.writeHead(200);
            res.end(JSON.stringify(result));
            return;
          }

          res.writeHead(404);
          res.end(JSON.stringify({ code: "not_found", error: "endpoint not found" }));
        })();
      }
    );

    const activeServer = server;
    await new Promise<void>((resolve, reject) => {
      activeServer.once("error", reject);
      activeServer.listen(0, "127.0.0.1", () => {
        activeServer.off("error", reject);
        resolve();
      });
    });

    const address = activeServer.address();
    if (!address || typeof address === "string") {
      throw new Error("Failed to resolve mock agent peer address");
    }
    const port = address.port;
    const stop = async () => {
      if (stopped) {
        return;
      }
      stopped = true;
      try {
        await new Promise<void>((resolve) => {
          activeServer.close(() => resolve());
          activeServer.closeAllConnections();
        });
      } finally {
        fs.rmSync(certDir, { recursive: true, force: true });
      }
    };
    instanceCleanupHooks.get(waygate)?.add(stop);

    return {
      addr: `127.0.0.1:${port}`,
      port,
      requests,
      stop
    };
  } catch (err) {
    if (server) {
      const s = server;
      await new Promise<void>((resolve) => {
        s.close(() => resolve());
        s.closeAllConnections();
      });
    }
    fs.rmSync(certDir, { recursive: true, force: true });
    throw err;
  }
}

export async function loginAsAdmin(page: Page, waygate: WaygateInstance): Promise<void> {
  await page.goto(waygate.adminBaseUrl);
  await page.locator("#wg-login-username").fill(waygate.adminUsername);
  await page.locator("#wg-login-password").fill(waygate.adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.locator("h1.wg-topbar-title")).toHaveText("Dashboard");
}

interface E2EFixtures {
  waygate: WaygateInstance;
  guardBrowserErrors: void;
}

function isExpectedBrowserProbeConsoleError(msg: ConsoleMessage): boolean {
  const text = msg.text();
  const url = msg.location().url;
  if (text.includes("401 (Unauthorized)") && url.endsWith("/api/v1/auth/me")) {
    return true;
  }
  if (text.includes("404 (Not Found)") && url.endsWith("/favicon.ico")) {
    return true;
  }
  return false;
}

function isAllowlistedConsoleError(page: Page, msg: ConsoleMessage): boolean {
  const matchers = expectedConsoleMatchers.get(page);
  if (!matchers || matchers.length === 0) {
    return false;
  }
  return matchers.some((fn) => fn(msg));
}

export const test = base.extend<E2EFixtures>({
  waygate: async ({}, use) => {
    const instance = await startWaygatedInstance();
    try {
      await use(instance);
    } finally {
      await instance.stop();
    }
  },
  guardBrowserErrors: [
    async ({ page }, use) => {
      const consoleErrors: string[] = [];
      const pageErrors: string[] = [];
      const onConsole = (msg: ConsoleMessage) => {
        if (
          msg.type() === "error" &&
          !isExpectedBrowserProbeConsoleError(msg) &&
          !isAllowlistedConsoleError(page, msg)
        ) {
          consoleErrors.push(`${msg.text()} (${msg.location().url || "unknown"})`);
        }
      };
      const onPageError = (err: Error) => {
        pageErrors.push(err.message);
      };
      page.on("console", onConsole);
      page.on("pageerror", onPageError);
      try {
        await use();
      } finally {
        page.off("console", onConsole);
        page.off("pageerror", onPageError);
        expectedConsoleMatchers.delete(page);
        expect(consoleErrors, `Unexpected console.error: ${consoleErrors.join("; ")}`).toEqual(
          []
        );
        expect(pageErrors, `Unexpected pageerror: ${pageErrors.join("; ")}`).toEqual([]);
      }
    },
    { auto: true }
  ]
});

export { expect };
