import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import https from 'node:https';
import type { AddressInfo } from 'node:net';
import path from 'node:path';

export interface MockUserTrafficDelta {
  email: string;
  uplink_bytes: number;
  downlink_bytes: number;
}

export interface MockUserOnlineIp {
  email: string;
  ip: string;
  last_seen?: number;
}

export interface MockInstalledCore {
  type: string;
  available: boolean;
  version?: string;
  service_active?: boolean;
  binary_path?: string;
  managed?: boolean;
}

export interface MockAgentFaultOptions {
  failApply: boolean;
  failValidate: boolean;
  failRestart: boolean;
  failProbe: boolean;
  failHostInfo: boolean;
  failMetrics: boolean;
  unreachable: boolean;
  rttMs: number;
  egressIp: string;
  coreVersion: string;
  coreType: 'none' | 'xray' | 'haproxy';
  installedCores: MockInstalledCore[];
  role: 'node' | 'exit' | 'relay';
  hostname: string;
  cpuPct: number;
  userTraffic: MockUserTrafficDelta[];
  userOnlineIps: MockUserOnlineIp[];
}

export interface RecordedAgentRequest {
  timestamp: string;
  method: string;
  path: string;
  body: unknown;
  statusCode: number;
}

export interface MockAgentStateSnapshot {
  options: MockAgentFaultOptions;
  coreConfig: string;
  configHash: string;
  lastGoodHash: string;
  activeInbounds: string[];
  coreRunning: boolean;
  requestsCount: number;
}

export interface MockAgentHandle {
  readonly port: number;
  readonly addr: string;
  readonly controlUrl?: string;
  setOptions(patch: Partial<MockAgentFaultOptions>): Promise<void>;
  getState(): Promise<MockAgentStateSnapshot>;
  getRequests(): Promise<RecordedAgentRequest[]>;
  clearRequests(): Promise<void>;
  reset(): Promise<void>;
}

export interface MockAgentServerConfig {
  pkiDir: string;
  certName: string;
  port?: number;
  withControlServer?: boolean;
  initialOptions?: Partial<MockAgentFaultOptions>;
}

const DEFAULT_OPTIONS: MockAgentFaultOptions = {
  failApply: false,
  failValidate: false,
  failRestart: false,
  failProbe: false,
  failHostInfo: false,
  failMetrics: false,
  unreachable: false,
  rttMs: 18,
  egressIp: '203.0.113.77',
  coreVersion: '25.1.1',
  coreType: 'xray',
  installedCores: [
    { type: 'xray', available: true, version: '25.1.1', binary_path: '/usr/local/bin/xray', managed: true },
    { type: 'haproxy', available: true, version: '2.8.5', binary_path: '/usr/sbin/haproxy', managed: false },
  ],
  role: 'node',
  hostname: 'mock-node-1.example.com',
  cpuPct: 14.2,
  userTraffic: [],
  userOnlineIps: [],
};

function sha256Hex(value: string): string {
  return crypto.createHash('sha256').update(value, 'utf8').digest('hex');
}

function extractActiveInbounds(coreType: string, rawConfig: string): string[] {
  if (coreType === 'haproxy') {
    const tags: string[] = [];
    for (const line of rawConfig.split(/\r?\n/)) {
      const match = /^\s*frontend\s+([^\s#]+)/.exec(line);
      if (match?.[1]) {
        tags.push(match[1]);
      }
    }
    return tags;
  }

  try {
    const parsed = JSON.parse(rawConfig) as { inbounds?: unknown };
    if (Array.isArray(parsed.inbounds)) {
      return parsed.inbounds
        .map((item) =>
          typeof item === 'object' && item !== null && typeof (item as { tag?: unknown }).tag === 'string'
            ? (item as { tag: string }).tag
            : null,
        )
        .filter((tag): tag is string => Boolean(tag));
    }
  } catch {
    // Non-JSON xray config or partial draft.
  }

  return [];
}

async function readJsonBody(req: http.IncomingMessage): Promise<unknown> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) {
    chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
  }
  const text = Buffer.concat(chunks).toString('utf8').trim();
  if (!text) return undefined;
  return JSON.parse(text) as unknown;
}

function sendJson(res: http.ServerResponse, statusCode: number, payload: unknown): void {
  const body = `${JSON.stringify(payload)}\n`;
  res.writeHead(statusCode, {
    'Content-Type': 'application/json; charset=utf-8',
    'Cache-Control': 'no-store',
    'Content-Length': Buffer.byteLength(body, 'utf8'),
  });
  res.end(body);
}

export class MockAgentServer implements MockAgentHandle {
  private readonly config: MockAgentServerConfig;
  private server: https.Server | null = null;
  private controlServer: http.Server | null = null;
  private boundPort = 0;
  private boundControlUrl: string | undefined;
  private readonly startedAtMs = Date.now();

  private options: MockAgentFaultOptions;
  private coreConfig = '';
  private configHash = '';
  private lastGoodHash = '';
  private activeInbounds: string[] = [];
  private coreRunning = true;
  private syncedUsersByInbound = new Map<string, Set<string>>();
  private requests: RecordedAgentRequest[] = [];

  constructor(config: MockAgentServerConfig) {
    this.config = config;
    this.options = { ...DEFAULT_OPTIONS, ...config.initialOptions };
  }

  get port(): number {
    return this.boundPort;
  }

  get addr(): string {
    return `127.0.0.1:${this.boundPort}`;
  }

  get controlUrl(): string | undefined {
    return this.boundControlUrl;
  }

  async start(): Promise<void> {
    if (this.server) return;

    const caPath = path.join(this.config.pkiDir, 'ca.crt');
    const certPath = path.join(this.config.pkiDir, 'nodes', `${this.config.certName}.crt`);
    const keyPath = path.join(this.config.pkiDir, 'nodes', `${this.config.certName}.key`);

    const server = https.createServer(
      {
        ca: fs.readFileSync(caPath),
        cert: fs.readFileSync(certPath),
        key: fs.readFileSync(keyPath),
        requestCert: true,
        rejectUnauthorized: true,
        minVersion: 'TLSv1.3',
      },
      (req, res) => {
        void this.handleAgentRequest(req, res);
      },
    );

    server.on('secureConnection', (tlsSocket) => {
      if (this.options.unreachable) {
        tlsSocket.destroy();
      }
    });

    await new Promise<void>((resolve, reject) => {
      server.once('error', reject);
      server.listen(this.config.port ?? 0, '127.0.0.1', () => {
        server.off('error', reject);
        resolve();
      });
    });

    this.server = server;
    this.boundPort = (server.address() as AddressInfo).port;

    if (this.config.withControlServer) {
      const controlServer = http.createServer((req, res) => {
        void this.handleControlRequest(req, res);
      });
      await new Promise<void>((resolve, reject) => {
        controlServer.once('error', reject);
        controlServer.listen(0, '127.0.0.1', () => {
          controlServer.off('error', reject);
          resolve();
        });
      });
      this.controlServer = controlServer;
      const controlPort = (controlServer.address() as AddressInfo).port;
      this.boundControlUrl = `http://127.0.0.1:${controlPort}`;
    }
  }

  async stop(): Promise<void> {
    if (this.controlServer) {
      const ctrl = this.controlServer;
      this.controlServer = null;
      this.boundControlUrl = undefined;
      await new Promise<void>((resolve) => {
        ctrl.close(() => resolve());
      });
    }

    if (this.server) {
      const srv = this.server;
      this.server = null;
      this.boundPort = 0;
      srv.closeAllConnections?.();
      await new Promise<void>((resolve) => {
        srv.close(() => resolve());
      });
    }
  }

  setOptionsSync(patch: Partial<MockAgentFaultOptions>): void {
    this.options = { ...this.options, ...patch };
  }

  getRequestsSync(): RecordedAgentRequest[] {
    return [...this.requests];
  }

  clearRequestsSync(): void {
    this.requests = [];
  }

  resetSync(): void {
    this.options = { ...DEFAULT_OPTIONS, ...this.config.initialOptions };
    this.coreConfig = '';
    this.configHash = '';
    this.lastGoodHash = '';
    this.activeInbounds = [];
    this.coreRunning = true;
    this.syncedUsersByInbound.clear();
    this.requests = [];
  }

  async setOptions(patch: Partial<MockAgentFaultOptions>): Promise<void> {
    this.setOptionsSync(patch);
  }

  async getState(): Promise<MockAgentStateSnapshot> {
    return {
      options: { ...this.options },
      coreConfig: this.coreConfig,
      configHash: this.configHash,
      lastGoodHash: this.lastGoodHash,
      activeInbounds: [...this.activeInbounds],
      coreRunning: this.coreRunning,
      requestsCount: this.requests.length,
    };
  }

  async getRequests(): Promise<RecordedAgentRequest[]> {
    return this.getRequestsSync();
  }

  async clearRequests(): Promise<void> {
    this.clearRequestsSync();
  }

  async reset(): Promise<void> {
    this.resetSync();
  }

  private record(method: string, reqPath: string, body: unknown, statusCode: number): void {
    this.requests.push({
      timestamp: new Date().toISOString(),
      method,
      path: reqPath,
      body,
      statusCode,
    });
  }

  private async handleControlRequest(req: http.IncomingMessage, res: http.ServerResponse): Promise<void> {
    const reqPath = (req.url || '/').split('?')[0] || '/';
    try {
      if (req.method === 'GET' && reqPath === '/__control/state') {
        sendJson(res, 200, await this.getState());
        return;
      }
      if (req.method === 'GET' && reqPath === '/__control/requests') {
        sendJson(res, 200, { items: this.getRequestsSync() });
        return;
      }
      if (req.method === 'POST' && reqPath === '/__control/options') {
        const patch = (await readJsonBody(req)) as Partial<MockAgentFaultOptions> | undefined;
        if (patch) {
          this.setOptionsSync(patch);
        }
        sendJson(res, 200, await this.getState());
        return;
      }
      if (req.method === 'POST' && reqPath === '/__control/clear-requests') {
        this.clearRequestsSync();
        sendJson(res, 200, { ok: true });
        return;
      }
      if (req.method === 'POST' && reqPath === '/__control/reset') {
        this.resetSync();
        sendJson(res, 200, { ok: true });
        return;
      }
      sendJson(res, 404, { code: 'not_found', error: 'unknown control route' });
    } catch (err) {
      sendJson(res, 400, {
        code: 'bad_request',
        error: err instanceof Error ? err.message : 'control error',
      });
    }
  }

  private async handleAgentRequest(req: http.IncomingMessage, res: http.ServerResponse): Promise<void> {
    if (this.options.unreachable) {
      req.socket.destroy();
      return;
    }

    const method = (req.method || 'GET').toUpperCase();
    const reqPath = (req.url || '/').split('?')[0] || '/';

    let body: unknown;
    try {
      if (method === 'PUT' || method === 'POST') {
        body = await readJsonBody(req);
      }
    } catch {
      this.record(method, reqPath, undefined, 400);
      sendJson(res, 400, { code: 'bad_request', error: 'invalid JSON body' });
      return;
    }

    const respond = (statusCode: number, payload: unknown): void => {
      this.record(method, reqPath, body, statusCode);
      sendJson(res, statusCode, payload);
    };

    if (reqPath === '/agent/v1/health') {
      if (method !== 'GET') {
        res.setHeader('Allow', 'GET');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const uptimeSec = Math.max(1, Math.floor((Date.now() - this.startedAtMs) / 1000));
      const coreConfigured = this.options.coreType !== 'none';
      const coreRunning = coreConfigured && this.coreRunning;
      const installedCores = this.options.installedCores.map((entry) => ({
        ...entry,
        service_active: coreRunning && entry.type === this.options.coreType,
      }));
      respond(200, {
        agent_version: '2.0.0-mock',
        xray_version: this.options.coreType === 'xray' ? this.options.coreVersion : '',
        xray_running: this.options.coreType === 'xray' ? coreRunning : false,
        core_type: this.options.coreType,
        core_version: coreConfigured ? this.options.coreVersion : '',
        core_running: coreRunning,
        core_configured: coreConfigured,
        installed_cores: installedCores,
        capabilities: {
          supports_client_termination: this.options.coreType === 'xray',
          supports_l4_passthrough: this.options.coreType === 'haproxy',
          supports_live_user_sync: this.options.coreType === 'xray',
          supports_traffic_stats: this.options.coreType === 'xray',
          supports_graceful_reload: true,
          supports_raw_config: true,
          supports_template_mode: true,
          supports_core_switch: true,
        },
        config_hash: this.configHash,
        uptime_sec: uptimeSec,
        active_inbounds: this.activeInbounds,
        role: this.options.role,
        cert_expiry_days: 1095,
      });
      return;
    }

    if (reqPath === '/agent/v1/metrics') {
      if (method !== 'GET') {
        res.setHeader('Allow', 'GET');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      if (this.options.failMetrics) {
        respond(500, { code: 'metrics_error', error: 'simulated host metrics error' });
        return;
      }
      const uptimeSec = Math.max(1, Math.floor((Date.now() - this.startedAtMs) / 1000));
      respond(200, {
        timestamp: Math.floor(Date.now() / 1000),
        system: {
          cpu_pct: this.options.cpuPct,
          mem_used_bytes: 536_870_912,
          mem_total_bytes: 2_147_483_648,
          mem_avail_bytes: 1_610_612_736,
          net_rx_bytes: 10_485_760,
          net_tx_bytes: 20_971_520,
          net_rx_bps: 125_000,
          net_tx_bps: 250_000,
          disk_used_bytes: 5_368_709_120,
          disk_total_bytes: 21_474_836_480,
          disk_used_pct: 25.0,
          load1: 0.35,
          load5: 0.28,
          load15: 0.22,
          uptime_sec: uptimeSec,
        },
        user_traffic: this.options.userTraffic,
        user_online_ips: this.options.userOnlineIps.map((entry) => ({
          email: entry.email,
          ip: entry.ip,
          last_seen: entry.last_seen ?? Math.floor(Date.now() / 1000),
        })),
      });
      return;
    }

    if (reqPath === '/agent/v1/hostinfo') {
      if (method !== 'GET') {
        res.setHeader('Allow', 'GET');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      if (this.options.failHostInfo) {
        respond(500, { code: 'hostinfo_error', error: 'simulated hostinfo collection failure' });
        return;
      }
      const uptimeSec = Math.max(60, Math.floor((Date.now() - this.startedAtMs) / 1000));
      respond(200, {
        timestamp: Math.floor(Date.now() / 1000),
        hostname: this.options.hostname,
        os: 'linux',
        distro: 'Debian GNU/Linux 12 (bookworm)',
        distro_id: 'debian',
        kernel: '6.1.0-25-amd64',
        arch: 'amd64',
        uptime_sec: uptimeSec,
        cpu: {
          model: 'AMD EPYC 7763 64-Core Processor',
          cores: 4,
        },
        memory: {
          ram_total_bytes: 2_147_483_648,
          ram_used_bytes: 536_870_912,
          ram_avail_bytes: 1_610_612_736,
          swap_total_bytes: 0,
          swap_avail_bytes: 0,
          swap_used_bytes: 0,
        },
        disks: [
          {
            mountpoint: '/',
            device: '/dev/vda1',
            fs_type: 'ext4',
            total_bytes: 21_474_836_480,
            used_bytes: 5_368_709_120,
            avail_bytes: 16_106_127_360,
            used_pct: 25.0,
          },
        ],
        interfaces: [
          {
            name: 'eth0',
            ipv4: ['192.0.2.10/24'],
            ipv6: ['2001:db8::10/64'],
            mtu: 1500,
            state: 'up',
            mac: '02:00:00:00:00:10',
          },
          {
            name: 'wg0',
            ipv4: ['10.250.0.10/24'],
            ipv6: [],
            mtu: 1420,
            state: 'up',
          },
        ],
        tcp_congestion: 'bbr',
        connections: {
          tcp: 42,
          udp: 8,
          tcp_time_wait: 3,
          total: 50,
        },
      });
      return;
    }

    if (reqPath === '/agent/v1/core/config') {
      if (method === 'GET') {
        respond(200, {
          core_type: this.options.coreType,
          core_version: this.options.coreVersion,
          core_running: this.coreRunning,
          config: this.coreConfig,
          config_hash: this.configHash,
          active_inbounds: this.activeInbounds,
          last_good_hash: this.lastGoodHash,
        });
        return;
      }

      if (method === 'PUT') {
        const reqBody = body as
          | {
              core_type?: string;
              config?: string;
              expected_hash?: string;
              no_restart?: boolean;
              graceful_reload?: boolean;
            }
          | undefined;
        const cfgText = typeof reqBody?.config === 'string' ? reqBody.config : '';
        const expectedHash = typeof reqBody?.expected_hash === 'string' ? reqBody.expected_hash : '';
        if (!cfgText || !expectedHash) {
          respond(400, { code: 'bad_request', error: 'config and expected_hash are required' });
          return;
        }
        const reqCoreType =
          reqBody?.core_type === 'haproxy' || reqBody?.core_type === 'xray'
            ? reqBody.core_type
            : this.options.coreType;
        const actualHash = sha256Hex(cfgText);
        if (actualHash.toLowerCase() !== expectedHash.toLowerCase()) {
          respond(400, { code: 'bad_request', error: 'config SHA-256 does not match expected_hash' });
          return;
        }
        if (this.options.failApply) {
          respond(200, {
            applied: false,
            core_type: reqCoreType,
            core_version: this.options.coreVersion,
            config_hash: this.configHash,
            rolled_back: true,
            error: 'simulated agent apply failure',
          });
          return;
        }

        this.options.coreType = reqCoreType;
        this.coreConfig = cfgText;
        this.configHash = actualHash;
        this.lastGoodHash = actualHash;
        this.activeInbounds = extractActiveInbounds(reqCoreType, cfgText);
        this.coreRunning = true;

        respond(200, {
          applied: true,
          core_type: reqCoreType,
          core_version: this.options.coreVersion,
          config_hash: actualHash,
        });
        return;
      }

      res.setHeader('Allow', 'GET, PUT');
      respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
      return;
    }

    if (reqPath === '/agent/v1/core/validate') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const reqBody = body as { core_type?: string; config?: string } | undefined;
      const cfgText = typeof reqBody?.config === 'string' ? reqBody.config : '';
      if (!cfgText) {
        respond(400, { code: 'bad_request', error: 'config is required' });
        return;
      }
      const reqCoreType =
        reqBody?.core_type === 'haproxy' || reqBody?.core_type === 'xray'
          ? reqBody.core_type
          : this.options.coreType;
      const actualHash = sha256Hex(cfgText);

      if (this.options.failValidate) {
        respond(200, {
          valid: false,
          core_type: reqCoreType,
          core_version: this.options.coreVersion,
          config_hash: actualHash,
          error: 'simulated agent validation failure',
        });
        return;
      }

      if (reqCoreType === 'xray') {
        try {
          JSON.parse(cfgText);
        } catch (err) {
          respond(200, {
            valid: false,
            core_type: reqCoreType,
            core_version: this.options.coreVersion,
            config_hash: actualHash,
            error: err instanceof Error ? err.message : 'invalid xray JSON config',
          });
          return;
        }
      }

      respond(200, {
        valid: true,
        core_type: reqCoreType,
        core_version: this.options.coreVersion,
        config_hash: actualHash,
      });
      return;
    }

    if (reqPath === '/agent/v1/core/activate') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const reqBody = body as { core_type?: string } | undefined;
      const targetCore = (reqBody?.core_type ?? '').trim().toLowerCase();
      if (targetCore !== 'none' && targetCore !== 'xray' && targetCore !== 'haproxy') {
        respond(400, { code: 'bad_request', error: `unsupported core_type "${targetCore}"` });
        return;
      }
      if (targetCore !== 'none') {
        const installed = this.options.installedCores.find((c) => c.type === targetCore);
        if (installed && !installed.available) {
          respond(409, { code: 'core_unavailable', error: `${targetCore} is not installed on this host` });
          return;
        }
      }
      const prevCore = this.options.coreType;
      const stoppedPrevious = prevCore !== 'none' && prevCore !== targetCore;
      this.options.coreType = targetCore;
      this.coreRunning = targetCore !== 'none';
      if (prevCore !== targetCore) {
        this.coreConfig = '';
        this.configHash = '';
        this.activeInbounds = [];
      }
      const activeEntry = this.options.installedCores.find((c) => c.type === targetCore);
      const version = targetCore === 'none' ? '' : (activeEntry?.version ?? this.options.coreVersion);
      const installedCores = this.options.installedCores.map((entry) => ({
        ...entry,
        service_active: this.coreRunning && entry.type === targetCore,
      }));
      respond(200, {
        core_type: targetCore,
        previous_core_type: prevCore,
        stopped_previous: stoppedPrevious,
        active: this.coreRunning,
        core_version: version,
        installed_cores: installedCores,
        capabilities: {
          supports_client_termination: targetCore === 'xray',
          supports_l4_passthrough: targetCore === 'haproxy',
          supports_live_user_sync: targetCore === 'xray',
          supports_traffic_stats: targetCore === 'xray',
          supports_graceful_reload: true,
          supports_raw_config: true,
          supports_template_mode: true,
          supports_core_switch: true,
        },
      });
      return;
    }

    if (reqPath === '/agent/v1/core/stop') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      this.coreRunning = false;
      respond(200, { stopped: true, core_type: this.options.coreType });
      return;
    }

    if (reqPath === '/agent/v1/core/restart') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const reqBody = body as { graceful_reload?: boolean } | undefined;
      if (this.options.failRestart) {
        respond(200, {
          restarted: false,
          core_type: this.options.coreType,
          core_version: this.options.coreVersion,
          error: 'simulated agent restart failure',
        });
        return;
      }
      this.coreRunning = true;
      respond(200, {
        restarted: true,
        core_type: this.options.coreType,
        core_version: this.options.coreVersion,
        reloaded: Boolean(reqBody?.graceful_reload),
      });
      return;
    }

    if (reqPath === '/agent/v1/xray/users/sync') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      if (this.options.coreType !== 'xray') {
        respond(409, {
          code: 'core_type_mismatch',
          error: `node core_type is "${this.options.coreType}", not xray`,
        });
        return;
      }
      const reqBody = body as
        { inbounds?: Array<{ tag?: string; users?: Array<{ uuid?: string; email?: string }> }> } | undefined;
      if (!reqBody || !Array.isArray(reqBody.inbounds)) {
        respond(400, { code: 'bad_request', error: 'inbounds array is required' });
        return;
      }

      let added = 0;
      let removed = 0;
      let unchanged = 0;
      const nextMap = new Map<string, Set<string>>();

      for (const inbound of reqBody.inbounds) {
        const tag = typeof inbound.tag === 'string' ? inbound.tag : '';
        const prevUsers = this.syncedUsersByInbound.get(tag) ?? new Set<string>();
        const nextUsers = new Set<string>();
        for (const user of inbound.users ?? []) {
          const key = `${user.uuid ?? ''}:${user.email ?? ''}`;
          nextUsers.add(key);
          if (prevUsers.has(key)) {
            unchanged += 1;
          } else {
            added += 1;
          }
        }
        for (const prevKey of prevUsers) {
          if (!nextUsers.has(prevKey)) {
            removed += 1;
          }
        }
        nextMap.set(tag, nextUsers);
      }

      for (const [prevTag, prevUsers] of this.syncedUsersByInbound.entries()) {
        if (!nextMap.has(prevTag)) {
          removed += prevUsers.size;
        }
      }

      this.syncedUsersByInbound = nextMap;
      respond(200, { added, removed, unchanged });
      return;
    }

    if (reqPath === '/agent/v1/probe/upstream') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const reqBody = body as { outbound_json?: unknown } | undefined;
      if (!reqBody || reqBody.outbound_json === undefined) {
        respond(400, { code: 'invalid_request', error: 'outbound_json is required' });
        return;
      }
      if (this.options.failProbe) {
        respond(200, {
          ok: false,
          rtt_ms: 0,
          error: 'simulated upstream probe timeout',
        });
        return;
      }
      respond(200, {
        ok: true,
        rtt_ms: this.options.rttMs,
        egress_ip: this.options.egressIp,
        status_code: 200,
      });
      return;
    }

    if (reqPath === '/agent/v1/probe/transit') {
      if (method !== 'POST') {
        res.setHeader('Allow', 'POST');
        respond(405, { code: 'method_not_allowed', error: 'method not allowed' });
        return;
      }
      const reqBody = body as { target_ip?: string; port?: number; sni?: string; mode?: string } | undefined;
      if (!reqBody?.target_ip || !reqBody?.port) {
        respond(400, { code: 'invalid_request', error: 'target_ip and port are required' });
        return;
      }
      const mode = reqBody.mode || 'tls';
      if (mode === 'tls' && !reqBody.sni) {
        respond(400, { code: 'invalid_request', error: 'sni is required for tls probe' });
        return;
      }
      if (this.options.failProbe) {
        respond(200, {
          ok: false,
          rtt_ms: 0,
          error: 'simulated transit probe failure',
        });
        return;
      }
      respond(200, {
        ok: true,
        rtt_ms: this.options.rttMs,
      });
      return;
    }

    respond(404, { code: 'not_found', error: 'endpoint not found' });
  }
}

export function createMockAgentClient(controlUrl: string, port: number): MockAgentHandle {
  const addr = `127.0.0.1:${port}`;
  return {
    port,
    addr,
    controlUrl,
    async setOptions(patch: Partial<MockAgentFaultOptions>): Promise<void> {
      const res = await fetch(`${controlUrl}/__control/options`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(patch),
      });
      if (!res.ok) {
        throw new Error(`MockAgent control setOptions failed: ${res.status}`);
      }
    },
    async getState(): Promise<MockAgentStateSnapshot> {
      const res = await fetch(`${controlUrl}/__control/state`);
      if (!res.ok) {
        throw new Error(`MockAgent control getState failed: ${res.status}`);
      }
      return (await res.json()) as MockAgentStateSnapshot;
    },
    async getRequests(): Promise<RecordedAgentRequest[]> {
      const res = await fetch(`${controlUrl}/__control/requests`);
      if (!res.ok) {
        throw new Error(`MockAgent control getRequests failed: ${res.status}`);
      }
      const payload = (await res.json()) as { items: RecordedAgentRequest[] };
      return payload.items;
    },
    async clearRequests(): Promise<void> {
      const res = await fetch(`${controlUrl}/__control/clear-requests`, { method: 'POST' });
      if (!res.ok) {
        throw new Error(`MockAgent control clearRequests failed: ${res.status}`);
      }
    },
    async reset(): Promise<void> {
      const res = await fetch(`${controlUrl}/__control/reset`, { method: 'POST' });
      if (!res.ok) {
        throw new Error(`MockAgent control reset failed: ${res.status}`);
      }
    },
  };
}
