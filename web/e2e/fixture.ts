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
  securityWebhookSecret?: string;
  stop: () => Promise<void>;
}

export interface StartWaygatedOptions {
  withExamplePlugin?: boolean;
  withExampleDnsPlugin?: boolean;
  metricsIntervalSec?: number;
  securityWebhook?: {
    enabled: boolean;
    secret?: string;
    rateLimitPerMin?: number;
  };
}

export interface MockHostInfoResponse {
  timestamp: number;
  hostname: string;
  os: string;
  distro: string;
  distro_id?: string;
  kernel: string;
  arch: string;
  uptime_sec: number;
  cpu: { model: string; cores: number };
  memory: {
    ram_total_bytes: number;
    ram_used_bytes: number;
    ram_avail_bytes: number;
    swap_total_bytes: number;
    swap_avail_bytes: number;
    swap_used_bytes: number;
  };
  disks: Array<{
    mountpoint: string;
    device: string;
    fs_type: string;
    total_bytes: number;
    used_bytes: number;
    avail_bytes: number;
    used_pct: number;
  }>;
  interfaces: Array<{
    name: string;
    ipv4: string[];
    ipv6: string[];
    mtu: number;
    state: string;
    mac?: string;
  }>;
  tcp_congestion: string;
  connections: {
    tcp: number;
    udp: number;
    tcp_time_wait?: number;
    total: number;
  };
}

export interface MockHealthResponse {
  agent_version: string;
  xray_version: string;
  xray_running: boolean;
  core_type?: string;
  core_version?: string;
  core_running?: boolean;
  config_hash: string;
  uptime_sec: number;
  active_inbounds: string[];
  role: string;
  cert_expiry_days?: number;
}

export interface MockMetricsResponse {
  timestamp: number;
  system: {
    cpu_pct: number;
    mem_used_bytes: number;
    mem_total_bytes: number;
    mem_avail_bytes: number;
    net_rx_bytes: number;
    net_tx_bytes: number;
    net_rx_bps: number;
    net_tx_bps: number;
    disk_used_bytes: number;
    disk_total_bytes: number;
    disk_used_pct: number;
    load1: number;
    load5: number;
    load15: number;
    uptime_sec: number;
  };
  user_traffic: Array<{
    email: string;
    uplink_bytes: number;
    downlink_bytes: number;
  }>;
  user_online_ips?: Array<{
    email: string;
    ip: string;
    last_seen: number;
  }>;
}

export interface MockMetricsPatch {
  timestamp?: number;
  system?: Partial<MockMetricsResponse["system"]>;
  user_traffic?: MockMetricsResponse["user_traffic"];
  user_online_ips?: MockMetricsResponse["user_online_ips"];
}

export interface MockRestartResponse {
  restarted: boolean;
  xray_version?: string;
  error?: string;
}

export interface MockUpstreamProbeRequest {
  outbound_json?: unknown;
  dialer_chain_json?: unknown[];
  probe_url?: string;
  timeout_sec?: number;
}

export interface MockUpstreamProbeResult {
  ok: boolean;
  rtt_ms?: number;
  egress_ip?: string;
  status_code?: number;
  error?: string;
}

export interface MockTransitProbeRequest {
  target_ip?: string;
  port?: number;
  sni?: string;
  timeout_sec?: number;
  dialer_outbound_json?: unknown;
  dialer_chain_json?: unknown[];
}

export interface MockTransitProbeResult {
  ok: boolean;
  rtt_ms?: number;
  error?: string;
}

export interface MockAgentPeerOptions {
  nodeName: string;
  coreType?: "xray" | "haproxy";
  enableCoreEndpoints?: boolean;
  onValidateCoreConfig?: (req: { core_type?: string; config: string }) => {
    valid: boolean;
    error?: string;
  };
  upstreamProbeResult?: MockUpstreamProbeResult;
  transitProbeResult?: MockTransitProbeResult;
  onUpstreamProbe?: (
    req: MockUpstreamProbeRequest
  ) => MockUpstreamProbeResult | Promise<MockUpstreamProbeResult>;
  onTransitProbe?: (
    req: MockTransitProbeRequest
  ) => MockTransitProbeResult | Promise<MockTransitProbeResult>;
  hostInfoResult?: Partial<MockHostInfoResponse>;
  healthResult?: Partial<MockHealthResponse>;
  metricsResult?: MockMetricsPatch;
  restartResult?: MockRestartResponse;
  offline?: boolean;
  hostInfoOffline?: boolean;
}

export interface MockAgentPeer {
  addr: string;
  port: number;
  requests: Array<{ method: string; path: string; body: unknown }>;
  setOffline: (offline: boolean) => void;
  setHostInfoOffline: (offline: boolean) => void;
  setHealthResult: (patch: Partial<MockHealthResponse>) => void;
  setMetricsResult: (patch: MockMetricsPatch) => void;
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
    if (opts.withExamplePlugin || opts.withExampleDnsPlugin) {
      providersDir = path.join(rootDir, "providers.d");
      fs.mkdirSync(providersDir, { mode: 0o700 });
      fs.chmodSync(providersDir, 0o700);

      const repoRoot = path.resolve(import.meta.dirname, "../..");
      const buildTarget = opts.withExamplePlugin
        ? path.join(providersDir, "example-vm")
        : path.join(providersDir, "example-dns");
      const buildRes = spawnSync(
        "go",
        ["build", "-o", buildTarget, "./cmd/waygate-provider-example"],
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
      fs.chmodSync(buildTarget, 0o755);

      if (opts.withExamplePlugin && opts.withExampleDnsPlugin) {
        const dnsTarget = path.join(providersDir, "example-dns");
        fs.copyFileSync(buildTarget, dnsTarget);
        fs.chmodSync(dnsTarget, 0o755);
      }
    }

    const metricsIntervalSec =
      opts.metricsIntervalSec !== undefined
        ? Math.max(5, Math.min(300, Math.floor(opts.metricsIntervalSec)))
        : undefined;

    let securityWebhookSecret: string | undefined;
    let securityWebhookConfig: Record<string, unknown> | undefined;
    if (opts.securityWebhook?.enabled) {
      securityWebhookSecret = opts.securityWebhook.secret ?? "waygate-e2e-webhook-secret-0001";
      const secretPath = path.join(rootDir, "webhook.secret");
      fs.writeFileSync(secretPath, `${securityWebhookSecret}\n`, { mode: 0o600 });
      fs.chmodSync(secretPath, 0o600);
      securityWebhookConfig = {
        enabled: true,
        secret_file: secretPath,
        ...(opts.securityWebhook.rateLimitPerMin !== undefined
          ? { rate_limit_per_min: opts.securityWebhook.rateLimitPerMin }
          : {})
      };
    }

    const { adminPort, subPort } = await allocateTwoPorts();
    const configPath = path.join(rootDir, "waygated.json");
    const configPayload = {
      data_dir: dataDir,
      db_path: path.join(dataDir, "waygate.db"),
      master_key_path: path.join(dataDir, "master.key"),
      pki_dir: pkiDir,
      ...(providersDir ? { providers_dir: providersDir } : {}),
      ...(metricsIntervalSec !== undefined
        ? {
            metrics_interval_sec: metricsIntervalSec,
            agent_timeout_sec: Math.min(5, metricsIntervalSec)
          }
        : {}),
      ...(securityWebhookConfig ? { security_webhook: securityWebhookConfig } : {}),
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
      securityWebhookSecret,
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
  let peerOffline = opts.offline ?? false;
  let hostInfoOffline = opts.hostInfoOffline ?? false;
  let healthOverride: Partial<MockHealthResponse> = { ...opts.healthResult };
  let metricsOverride: Omit<MockMetricsPatch, "system"> = {};
  if (opts.metricsResult?.timestamp !== undefined) {
    metricsOverride.timestamp = opts.metricsResult.timestamp;
  }
  if (opts.metricsResult?.user_traffic !== undefined) {
    metricsOverride.user_traffic = opts.metricsResult.user_traffic;
  }
  if (opts.metricsResult?.user_online_ips !== undefined) {
    metricsOverride.user_online_ips = opts.metricsResult.user_online_ips;
  }
  let systemOverride: Partial<MockMetricsResponse["system"]> = {
    ...opts.metricsResult?.system
  };
  let lastConfigHash = "";
  let lastAppliedCoreConfig = "";
  const coreEndpointsActive = opts.enableCoreEndpoints === true || opts.coreType === "haproxy";
  const peerCoreType = opts.coreType ?? "xray";
  const peerCoreVersion = peerCoreType === "haproxy" ? "3.0.8" : "25.3.6";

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
    const nodeCertPath = path.join(certDir, `${opts.nodeName}.crt`);
    const cert = fs.readFileSync(nodeCertPath);
    const key = fs.readFileSync(path.join(certDir, `${opts.nodeName}.key`));

    const nodesPkiDir = path.join(waygate.pkiDir, "nodes");
    fs.mkdirSync(nodesPkiDir, { recursive: true, mode: 0o700 });
    fs.chmodSync(nodesPkiDir, 0o700);
    const installedCertPath = path.join(nodesPkiDir, `${opts.nodeName}.crt`);
    fs.copyFileSync(nodeCertPath, installedCertPath);
    fs.chmodSync(installedCertPath, 0o600);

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
          if (
            peerOffline ||
            (method === "GET" && reqPath === "/agent/v1/hostinfo" && hostInfoOffline)
          ) {
            res.writeHead(503);
            res.end(JSON.stringify({ code: "agent_offline", error: "simulated offline" }));
            return;
          }
          if (method === "GET" && reqPath === "/agent/v1/hostinfo") {
            const payload: MockHostInfoResponse = {
              timestamp: Math.floor(Date.now() / 1000),
              hostname: opts.nodeName,
              os: "linux",
              distro: "Debian GNU/Linux 12 (bookworm)",
              distro_id: "debian",
              kernel: "6.8.0-45-generic",
              arch: "amd64",
              uptime_sec: 93720,
              cpu: { model: "AMD EPYC 7763", cores: 4 },
              memory: {
                ram_total_bytes: 4294967296,
                ram_used_bytes: 1610612736,
                ram_avail_bytes: 2684354560,
                swap_total_bytes: 1073741824,
                swap_avail_bytes: 805306368,
                swap_used_bytes: 268435456
              },
              disks: [
                {
                  mountpoint: "/",
                  device: "/dev/vda1",
                  fs_type: "ext4",
                  total_bytes: 42949672960,
                  used_bytes: 12884901888,
                  avail_bytes: 30064771072,
                  used_pct: 30.0
                }
              ],
              interfaces: [
                {
                  name: "eth0",
                  ipv4: ["198.51.100.10/24"],
                  ipv6: ["2001:db8::10/64"],
                  mtu: 1500,
                  state: "up",
                  mac: "02:00:00:00:00:01"
                },
                {
                  name: "wg0",
                  ipv4: ["10.250.0.2/24"],
                  ipv6: [],
                  mtu: 1420,
                  state: "up"
                }
              ],
              tcp_congestion: "bbr",
              connections: {
                tcp: 42,
                udp: 9,
                tcp_time_wait: 4,
                total: 51
              },
              ...opts.hostInfoResult
            };
            res.writeHead(200);
            res.end(JSON.stringify(payload));
            return;
          }
          if (method === "GET" && reqPath === "/agent/v1/health") {
            const payload: MockHealthResponse = {
              agent_version: "0.1.0",
              xray_version: "1.8.24",
              xray_running: true,
              ...(coreEndpointsActive
                ? {
                    core_type: peerCoreType,
                    core_version: peerCoreVersion,
                    core_running: true
                  }
                : {}),
              config_hash: lastConfigHash,
              uptime_sec: 3600,
              active_inbounds: peerCoreType === "haproxy" ? [] : ["client"],
              role: "node",
              ...healthOverride
            };
            res.writeHead(200);
            res.end(JSON.stringify(payload));
            return;
          }
          if (coreEndpointsActive && reqPath.startsWith("/agent/v1/core/")) {
            if (method === "GET" && reqPath === "/agent/v1/core/config") {
              res.writeHead(200);
              res.end(
                JSON.stringify({
                  core_type: peerCoreType,
                  core_version: peerCoreVersion,
                  core_running: true,
                  config: lastAppliedCoreConfig,
                  config_hash: lastConfigHash,
                  active_inbounds: peerCoreType === "haproxy" ? [] : ["client"],
                  last_good_hash: lastConfigHash
                })
              );
              return;
            }
            if (method === "PUT" && reqPath === "/agent/v1/core/config") {
              const payload = (body && typeof body === "object" ? body : {}) as {
                config?: string;
                expected_hash?: string;
              };
              lastAppliedCoreConfig = typeof payload.config === "string" ? payload.config : "";
              lastConfigHash = payload.expected_hash ?? "";
              res.writeHead(200);
              res.end(
                JSON.stringify({
                  applied: true,
                  core_type: peerCoreType,
                  core_version: peerCoreVersion,
                  config_hash: lastConfigHash
                })
              );
              return;
            }
            if (method === "POST" && reqPath === "/agent/v1/core/validate") {
              const payload = (body && typeof body === "object" ? body : {}) as {
                core_type?: string;
                config?: string;
              };
              const validation = opts.onValidateCoreConfig
                ? opts.onValidateCoreConfig({
                    core_type: payload.core_type,
                    config: typeof payload.config === "string" ? payload.config : ""
                  })
                : { valid: true };
              res.writeHead(200);
              res.end(
                JSON.stringify({
                  valid: validation.valid,
                  core_type: peerCoreType,
                  core_version: peerCoreVersion,
                  config_hash: lastConfigHash,
                  ...(validation.error ? { error: validation.error } : {})
                })
              );
              return;
            }
            if (method === "POST" && reqPath === "/agent/v1/core/restart") {
              res.writeHead(200);
              res.end(
                JSON.stringify({
                  restarted: true,
                  core_type: peerCoreType,
                  core_version: peerCoreVersion,
                  reloaded: peerCoreType === "haproxy"
                })
              );
              return;
            }
          }
          if (method === "GET" && reqPath === "/agent/v1/metrics") {
            const payload: MockMetricsResponse = {
              timestamp: Math.floor(Date.now() / 1000),
              user_traffic: [],
              ...metricsOverride,
              system: {
                cpu_pct: 22.5,
                mem_used_bytes: 1610612736,
                mem_total_bytes: 4294967296,
                mem_avail_bytes: 2684354560,
                net_rx_bytes: 1048576,
                net_tx_bytes: 2097152,
                net_rx_bps: 125000,
                net_tx_bps: 250000,
                disk_used_bytes: 12884901888,
                disk_total_bytes: 42949672960,
                disk_used_pct: 30.0,
                load1: 0.42,
                load5: 0.35,
                load15: 0.28,
                uptime_sec: 93720,
                ...systemOverride
              }
            };
            res.writeHead(200);
            res.end(JSON.stringify(payload));
            return;
          }
          if (method === "POST" && reqPath === "/agent/v1/xray/restart") {
            const payload: MockRestartResponse = opts.restartResult ?? {
              restarted: true,
              xray_version: "1.8.24"
            };
            res.writeHead(200);
            res.end(JSON.stringify(payload));
            return;
          }
          if (method === "PUT" && reqPath === "/agent/v1/xray/config") {
            const payload = (body && typeof body === "object" ? body : {}) as {
              expected_hash?: string;
            };
            lastConfigHash = payload.expected_hash ?? "";
            res.writeHead(200);
            res.end(
              JSON.stringify({
                applied: true,
                config_hash: lastConfigHash,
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
            const payload = (body ?? {}) as MockUpstreamProbeRequest;
            const result = opts.onUpstreamProbe
              ? await opts.onUpstreamProbe(payload)
              : (opts.upstreamProbeResult ?? {
                  ok: true,
                  rtt_ms: 14,
                  egress_ip: "203.0.113.55",
                  status_code: 204
                });
            res.writeHead(200);
            res.end(JSON.stringify(result));
            return;
          }
          if (method === "POST" && reqPath === "/agent/v1/probe/transit") {
            const payload = (body ?? {}) as MockTransitProbeRequest;
            const hasDialerOutbound = payload.dialer_outbound_json != null;
            const hasDialerChain =
              Array.isArray(payload.dialer_chain_json) && payload.dialer_chain_json.length > 0;
            if (hasDialerOutbound && hasDialerChain) {
              res.writeHead(400);
              res.end(
                JSON.stringify({
                  code: "invalid_request",
                  error: "specify either dialer_outbound_json or dialer_chain_json, not both"
                })
              );
              return;
            }
            const result = opts.onTransitProbe
              ? await opts.onTransitProbe(payload)
              : (opts.transitProbeResult ?? {
                  ok: true,
                  rtt_ms: 8
                });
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
      setOffline: (offline: boolean) => {
        peerOffline = offline;
      },
      setHostInfoOffline: (offline: boolean) => {
        hostInfoOffline = offline;
      },
      setHealthResult: (patch: Partial<MockHealthResponse>) => {
        healthOverride = { ...healthOverride, ...patch };
      },
      setMetricsResult: (patch: MockMetricsPatch) => {
        if (patch.timestamp !== undefined) {
          metricsOverride = { ...metricsOverride, timestamp: patch.timestamp };
        }
        if (patch.user_traffic !== undefined) {
          metricsOverride = { ...metricsOverride, user_traffic: patch.user_traffic };
        }
        if (patch.user_online_ips !== undefined) {
          metricsOverride = { ...metricsOverride, user_online_ips: patch.user_online_ips };
        }
        if (patch.system) {
          systemOverride = { ...systemOverride, ...patch.system };
        }
      },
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
  waygate: async ({ page }, use) => {
    const instance = await startWaygatedInstance();
    try {
      await use(instance);
    } finally {
      if (!page.isClosed()) {
        await page.goto("about:blank").catch(() => undefined);
      }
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
