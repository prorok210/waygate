import type { Schemas } from '@/api/types';
import { parseIngressConfig } from '@/modules/gateways';
import { MOCK_GATEWAYS, STORY_NOW } from './fixtures';
import { getMockNode } from './nodeStore';

let mockGateways: Schemas['GatewayDTO'][] = MOCK_GATEWAYS.map((gw) => ({
  ...gw,
  summary: { ...gw.summary },
}));
let nextGatewayId = 100;

export function resetMockGatewayStore(): void {
  mockGateways = MOCK_GATEWAYS.map((gw) => ({ ...gw, summary: { ...gw.summary } }));
  nextGatewayId = 100;
}

export function listMockGateways(): Schemas['GatewayDTO'][] {
  return mockGateways.map((gw) => ({ ...gw, summary: { ...gw.summary } }));
}

export function getMockGateway(id: number): Schemas['GatewayDTO'] | undefined {
  const gw = mockGateways.find((g) => g.id === id);
  return gw ? { ...gw, summary: { ...gw.summary } } : undefined;
}

function isForbiddenMockHost(host: string): boolean {
  const h = host.trim().toLowerCase();
  if (!h) return true;
  if (h === 'localhost' || h.endsWith('.localhost') || h.endsWith('.local') || h.endsWith('.internal')) {
    return true;
  }
  if (h === '::1' || h.startsWith('fc') || h.startsWith('fd') || h.startsWith('fe80:')) {
    return true;
  }
  if (
    h.startsWith('127.') ||
    h.startsWith('10.') ||
    h.startsWith('192.168.') ||
    h.startsWith('169.254.') ||
    h.startsWith('0.')
  ) {
    return true;
  }
  const m172 = /^172\.(\d+)\./.exec(h);
  if (m172) {
    const second = Number.parseInt(m172[1]!, 10);
    if (second >= 16 && second <= 31) return true;
  }
  return false;
}

function hasInsecureTlsFlag(rawConfig: string): boolean {
  return /(?:allowinsecure|skip[_-]?cert[_-]?verify|insecure)\s*=\s*(?:1|true|yes|on)/i.test(rawConfig);
}

interface MockValidationError {
  status: number;
  code: string;
  error: string;
}

function parseMockGatewayRaw(rawConfig: string):
  | {
      ok: true;
      protocol: Schemas['GatewayDTO']['protocol'];
      host: string;
      port: number;
      transport: string;
      security: string;
      sni: string;
      derivedName: string;
    }
  | { ok: false; err: MockValidationError } {
  const trimmed = rawConfig.trim();
  if (!trimmed) {
    return { ok: false, err: { status: 400, code: 'bad_request', error: 'raw_config is required' } };
  }
  if (hasInsecureTlsFlag(trimmed)) {
    return {
      ok: false,
      err: {
        status: 400,
        code: 'bad_request',
        error: 'insecure TLS certificate verification bypass is forbidden',
      },
    };
  }
  const parsed = parseIngressConfig(trimmed);
  if (!parsed.ok || !parsed.state) {
    return {
      ok: false,
      err: { status: 400, code: 'bad_request', error: 'invalid or unsupported upstream configuration' },
    };
  }
  const st = parsed.state;
  const host = st.host.trim();
  const port = Number.parseInt(st.port, 10);
  if (isForbiddenMockHost(host)) {
    return {
      ok: false,
      err: { status: 400, code: 'bad_request', error: 'upstream target address is forbidden' },
    };
  }
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return {
      ok: false,
      err: { status: 400, code: 'bad_request', error: 'invalid upstream port' },
    };
  }

  const transport =
    st.protocol === 'wireguard'
      ? 'udp'
      : st.protocol === 'shadowsocks' || st.protocol === 'socks' || st.protocol === 'http'
        ? 'tcp'
        : st.transport;
  const security =
    st.protocol === 'wireguard'
      ? 'wireguard'
      : st.protocol === 'shadowsocks'
        ? st.cipher
        : st.protocol === 'socks'
          ? 'none'
          : st.protocol === 'http'
            ? st.httpScheme === 'https'
              ? 'tls'
              : 'none'
            : st.security;

  return {
    ok: true,
    protocol: st.protocol,
    host,
    port,
    transport,
    security,
    sni: st.sni,
    derivedName: parsed.fragmentName || `${st.protocol}-${host}`,
  };
}

function checkMockProbeNode(nodeId?: number): MockValidationError | null {
  if (!nodeId || nodeId <= 0) return null;
  const node = getMockNode(nodeId);
  if (!node) {
    return { status: 404, code: 'not_found', error: 'gateway or node not found' };
  }
  if (!node.enabled) {
    return { status: 409, code: 'conflict', error: 'selected probe node is disabled' };
  }
  if ((node.core_type ?? 'xray') !== 'xray') {
    return {
      status: 409,
      code: 'core_not_configured',
      error: 'selected probe node does not have xray core configured',
    };
  }
  return null;
}

export function createMockGateway(
  body: Partial<Schemas['CreateGatewayRequest']>,
): { status: 201; data: Schemas['GatewayDTO'] } | { status: number; data: { code: string; error: string } } {
  const parsed = parseMockGatewayRaw(body.raw_config ?? '');
  if (!parsed.ok) {
    return { status: parsed.err.status, data: { code: parsed.err.code, error: parsed.err.error } };
  }
  const name = body.name?.trim() || parsed.derivedName;
  if (mockGateways.some((g) => g.name.toLowerCase() === name.toLowerCase())) {
    return { status: 409, data: { code: 'conflict', error: 'gateway with this name already exists' } };
  }
  const created: Schemas['GatewayDTO'] = {
    id: nextGatewayId++,
    name,
    protocol: parsed.protocol,
    summary: {
      protocol: parsed.protocol,
      host: parsed.host,
      port: parsed.port,
      transport: parsed.transport,
      security: parsed.security,
      ...(parsed.sni ? { sni: parsed.sni } : {}),
    },
    last_probe_ok: null,
    last_probe_rtt_ms: 0,
    last_probe_egress_ip: '',
    last_probe_error: '',
    last_probe_at: null,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  mockGateways = [...mockGateways, created];
  return { status: 201, data: created };
}

export function patchMockGateway(
  id: number,
  body: Partial<Schemas['PatchGatewayRequest']>,
): { status: number; data: Schemas['GatewayDTO'] | { code: string; error: string } } {
  const idx = mockGateways.findIndex((g) => g.id === id);
  if (idx === -1) {
    return { status: 404, data: { code: 'not_found', error: 'gateway not found' } };
  }
  const current = mockGateways[idx]!;
  let next: Schemas['GatewayDTO'] = { ...current, summary: { ...current.summary }, updated_at: STORY_NOW };

  if (body.name !== undefined) {
    const clean = body.name.trim();
    if (!clean) return { status: 400, data: { code: 'bad_request', error: 'invalid gateway name' } };
    next.name = clean;
  }
  if (body.raw_config !== undefined) {
    const parsed = parseMockGatewayRaw(body.raw_config);
    if (!parsed.ok) {
      return { status: parsed.err.status, data: { code: parsed.err.code, error: parsed.err.error } };
    }
    next = {
      ...next,
      protocol: parsed.protocol,
      summary: {
        protocol: parsed.protocol,
        host: parsed.host,
        port: parsed.port,
        transport: parsed.transport,
        security: parsed.security,
        ...(parsed.sni ? { sni: parsed.sni } : {}),
      },
    };
  }
  mockGateways = mockGateways.map((g) => (g.id === id ? next : g));
  return { status: 200, data: next };
}

export function deleteMockGateway(id: number): boolean {
  const exists = mockGateways.some((g) => g.id === id);
  if (!exists) return false;
  mockGateways = mockGateways.filter((g) => g.id !== id);
  return true;
}

export function probeMockRawGateway(body: Partial<Schemas['ProbeRawGatewayRequest']>): {
  status: number;
  data: Schemas['ProbeResultDTO'] | { code: string; error: string };
} {
  const parsed = parseMockGatewayRaw(body.raw_config ?? '');
  if (!parsed.ok) {
    return { status: parsed.err.status, data: { code: parsed.err.code, error: parsed.err.error } };
  }
  const nodeErr = checkMockProbeNode(body.node_id);
  if (nodeErr) {
    return { status: nodeErr.status, data: { code: nodeErr.code, error: nodeErr.error } };
  }
  if (parsed.host.includes('fail') || parsed.host.includes('timeout')) {
    return {
      status: 200,
      data: {
        ok: false,
        rtt_ms: 1502,
        error: 'tls handshake timeout',
        probed_at: STORY_NOW,
      },
    };
  }
  const isIp = /^\d+\.\d+\.\d+\.\d+$/.test(parsed.host);
  return {
    status: 200,
    data: {
      ok: true,
      rtt_ms: 24,
      egress_ip: isIp ? parsed.host : '203.0.113.55',
      probed_at: STORY_NOW,
    },
  };
}

export function probeMockSavedGateway(
  id: number,
  body: Partial<Schemas['ProbeGatewayRequest']>,
): { status: number; data: Schemas['ProbeResultDTO'] | { code: string; error: string } } {
  const gw = mockGateways.find((g) => g.id === id);
  if (!gw) {
    return { status: 404, data: { code: 'not_found', error: 'gateway not found' } };
  }
  const nodeErr = checkMockProbeNode(body.node_id);
  if (nodeErr) {
    return { status: nodeErr.status, data: { code: nodeErr.code, error: nodeErr.error } };
  }
  const result: Schemas['ProbeResultDTO'] = {
    ok: true,
    rtt_ms: 26,
    egress_ip: gw.summary?.host || '203.0.113.55',
    probed_at: STORY_NOW,
  };
  mockGateways = mockGateways.map((g) =>
    g.id === id
      ? {
          ...g,
          last_probe_ok: result.ok,
          last_probe_rtt_ms: result.rtt_ms,
          last_probe_egress_ip: result.egress_ip ?? '',
          last_probe_error: '',
          last_probe_at: STORY_NOW,
          updated_at: STORY_NOW,
        }
      : g,
  );
  return { status: 200, data: result };
}
