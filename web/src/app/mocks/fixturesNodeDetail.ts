import type { Schemas } from '@/api/types';
import { listMockChains } from './chainStore';
import { renderMockNamedInboundBlocks } from './clientInboundsProjection';
import { MOCK_PROVIDER_CATALOG, STORY_NOW_UNIX } from './fixtures';
import { listMockIpChecks } from './ipStore';
import { buildMockNodeMetricSummary, getMockNode, isMockNodeConfigured } from './nodeStore';
import { isMockNodePending } from './pendingStore';
import { listMockProviders } from './providerStore';

export function buildMockNodeDetail(nodeId: number): Schemas['NodeDetailDTO'] | null {
  const node = getMockNode(nodeId);
  if (!node) return null;
  const metric = buildMockNodeMetricSummary(node);
  const configured = isMockNodeConfigured(node);
  const providers = listMockProviders();
  const dnsProvider = providers.find((p) => p.id === node.dns_provider_id);
  const dnsDesc = MOCK_PROVIDER_CATALOG.find((c) => c.kind === dnsProvider?.kind);

  const certSerial = node.last_cert_serial_hex || `04a1b2${String(nodeId).padStart(2, '0')}`;
  const certNotAfter =
    node.last_cert_expires_at ?? (nodeId === 3 ? '2026-12-12T00:00:00Z' : '2027-06-01T00:00:00Z');

  return {
    node: {
      ...node,
      last_cert_serial_hex: certSerial,
      last_cert_expires_at: certNotAfter,
    },
    chains: listMockChains().filter((c) => c.hops.some((h) => h.kind === 'node' && h.node_id === nodeId)),
    dns_provider:
      dnsProvider && dnsDesc
        ? {
            id: dnsProvider.id,
            name: dnsProvider.name,
            kind: dnsProvider.kind,
            category: dnsProvider.category,
            configured_keys: dnsProvider.configured_keys,
            capabilities: dnsDesc.capabilities,
            meta: node.dns_provider_meta,
          }
        : null,
    latest_ip_checks: listMockIpChecks({ nodeId }),
    latest_metrics: {
      ts: STORY_NOW_UNIX,
      active_users: metric.active_users,
      cpu_pct: metric.cpu_pct,
      disk_used_pct: metric.disk_used_pct,
      load1: metric.load1,
      mem_total_bytes: metric.mem_total_bytes,
      mem_used_bytes: metric.mem_used_bytes,
      net_rx_bps: metric.net_rx_bps,
      net_tx_bps: metric.net_tx_bps,
      xray_up: metric.xray_up,
    },
    mtls_cert: {
      status: nodeId === 3 ? 'expiring_soon' : 'valid',
      subject_cn: `${node.name}.waygate.internal`,
      serial: certSerial,
      not_before: '2026-06-01T00:00:00Z',
      not_after: certNotAfter,
      days_left: nodeId === 3 ? 10 : 181,
    },
    xray_status: {
      xray_up: configured ? metric.xray_up : false,
      active_users: configured ? metric.active_users : 0,
      last_config_hash: configured ? node.last_config_hash : '',
      last_error: node.last_error,
      last_seen_at: node.last_seen_at,
      last_xray_version: configured ? node.last_xray_version || node.last_core_version || '' : '',
    },
  };
}

const MOCK_DISTRO_PROFILES = [
  { distro: 'Debian GNU/Linux 12 (bookworm)', distro_id: 'debian', kernel: '6.1.0-26-amd64' },
  { distro: 'Ubuntu 24.04.1 LTS', distro_id: 'ubuntu', kernel: '6.8.0-49-generic' },
  { distro: 'Alpine Linux v3.20', distro_id: 'alpine', kernel: '6.6.63-0-lts' },
  { distro: 'Rocky Linux 9.4 (Blue Onyx)', distro_id: 'rocky', kernel: '5.14.0-427.el9.x86_64' },
  { distro: 'Arch Linux', distro_id: 'arch', kernel: '6.12.4-arch1-1' },
] as const;

export function buildMockNodeHostInfo(nodeId: number): Schemas['NodeHostInfoDTO'] | null {
  const node = getMockNode(nodeId);
  if (!node) return null;
  const metric = buildMockNodeMetricSummary(node);
  const macSuffix = (nodeId % 254 || 1).toString(16).padStart(2, '0');
  const osProfile =
    MOCK_DISTRO_PROFILES[(nodeId - 1) % MOCK_DISTRO_PROFILES.length] ?? MOCK_DISTRO_PROFILES[0];
  return {
    node_id: node.id,
    hostname: `${node.name}.example.com`,
    os: 'linux',
    arch: 'amd64',
    distro: osProfile.distro,
    distro_id: osProfile.distro_id,
    kernel: osProfile.kernel,
    tcp_congestion: 'bbr',
    uptime_sec: 1_842_900 + nodeId * 3600,
    timestamp: STORY_NOW_UNIX,
    detected_ipv4: node.detected_ipv4 || node.public_ipv4 || undefined,
    detected_ipv6: node.detected_ipv6 || node.public_ipv6 || undefined,
    cpu: { cores: 4, model: 'AMD EPYC 7763 64-Core Processor' },
    memory: {
      ram_total_bytes: metric.mem_total_bytes,
      ram_used_bytes: metric.mem_used_bytes,
      ram_avail_bytes: Math.max(0, metric.mem_total_bytes - metric.mem_used_bytes),
      swap_total_bytes: 1_073_741_824,
      swap_used_bytes: 67_108_864,
      swap_avail_bytes: 1_006_632_960,
    },
    disks: [
      {
        device: '/dev/sda1',
        mountpoint: '/',
        fs_type: 'ext4',
        total_bytes: 42_949_672_960,
        used_bytes: 15_547_781_120,
        avail_bytes: 27_401_891_840,
        used_pct: metric.disk_used_pct,
      },
    ],
    interfaces: [
      {
        name: 'eth0',
        state: 'up',
        mtu: 1500,
        mac: `02:00:00:00:00:${macSuffix}`,
        ipv4: node.public_ipv4 ? [node.public_ipv4] : [],
        ipv6: node.public_ipv6 ? [node.public_ipv6] : [],
      },
      {
        name: 'wg0',
        state: 'up',
        mtu: 1420,
        ipv4: node.wg_ip ? [node.wg_ip] : [],
        ipv6: [],
      },
    ],
    connections: {
      tcp: 142 + nodeId * 18,
      tcp_time_wait: 19,
      udp: 24,
      total: 166 + nodeId * 18,
    },
  };
}

export function renderMockCoreConfig(
  node: Schemas['NodeDTO'],
  coreType: string,
  coreConfig: Record<string, unknown> = {},
): string {
  if (coreType === 'singbox') {
    const inbounds = Array.isArray(coreConfig.client_inbounds) ? coreConfig.client_inbounds : [];
    const doc = {
      log: { level: typeof coreConfig.log_level === 'string' ? coreConfig.log_level : 'warn' },
      inbounds: inbounds.map((ib) => {
        const rec = (ib ?? {}) as Record<string, unknown>;
        return {
          type: rec.protocol ?? 'hysteria2',
          tag: `client-in-${String(rec.tag ?? 'default')}`,
          listen: '::',
          listen_port: rec.port ?? 8443,
        };
      }),
      outbounds: [
        { type: 'direct', tag: 'direct' },
        { type: 'block', tag: 'block' },
      ],
    };
    return JSON.stringify(doc, null, 2);
  }
  if (coreType === 'haproxy') {
    const maxconn = typeof coreConfig.maxconn === 'number' ? coreConfig.maxconn : 4096;
    const listenPort =
      typeof coreConfig.default_listen_port === 'number' ? coreConfig.default_listen_port : 443;
    const sniMode = typeof coreConfig.sni_routing_mode === 'string' ? coreConfig.sni_routing_mode : 'auto';
    const sendProxy = coreConfig.send_proxy_v2 === true ? ' send-proxy-v2' : '';
    return [
      'global',
      `  maxconn ${maxconn}`,
      '',
      'defaults',
      '  mode tcp',
      '  timeout connect 5s',
      '  timeout client 60s',
      '  timeout server 60s',
      '',
      'frontend sni_in',
      '  mode tcp',
      `  bind *:${listenPort}`,
      `  # sni_routing_mode: ${sniMode}`,
      '  default_backend core_de_02',
      '',
      'backend core_de_02',
      '  mode tcp',
      `  server hop1 198.51.100.20:8444${sendProxy} check`,
      '',
    ].join('\n');
  }

  const securityMode =
    coreConfig.security_mode === 'tls' || coreConfig.security_mode === 'none'
      ? coreConfig.security_mode
      : 'reality';
  const clientTransport =
    typeof coreConfig.client_transport === 'string'
      ? coreConfig.client_transport
      : node.client_transport || 'xhttp';
  const transitTransport =
    typeof coreConfig.transit_transport === 'string'
      ? coreConfig.transit_transport
      : node.transit_transport || 'xhttp';
  const directPort =
    typeof coreConfig.direct_port === 'number' ? coreConfig.direct_port : node.direct_port || 8443;
  const transitPort =
    typeof coreConfig.transit_port === 'number' ? coreConfig.transit_port : node.transit_port || 8444;
  const xhttpPath = typeof coreConfig.xhttp_path === 'string' ? coreConfig.xhttp_path : '/xhttp';
  const xhttpMode = typeof coreConfig.xhttp_mode === 'string' ? coreConfig.xhttp_mode : 'auto';
  const xhttpHost = typeof coreConfig.xhttp_host === 'string' ? coreConfig.xhttp_host : '';
  const fingerprint =
    typeof coreConfig.client_fingerprint === 'string' ? coreConfig.client_fingerprint : 'firefox';
  const realitySni =
    typeof coreConfig.reality_sni === 'string' && coreConfig.reality_sni
      ? coreConfig.reality_sni
      : node.reality_sni || 'edge.example.com';
  const tlsSni =
    typeof coreConfig.tls_sni === 'string' && coreConfig.tls_sni
      ? coreConfig.tls_sni
      : node.public_domain || 'origin.example.com';
  const tlsAlpn = Array.isArray(coreConfig.tls_alpn)
    ? coreConfig.tls_alpn.filter((a): a is string => typeof a === 'string')
    : [];
  const noneListen = coreConfig.none_listen_addr === '::1' ? '::1' : '127.0.0.1';

  const clientStreamSettings: Record<string, unknown> = {
    network: clientTransport === 'vision' ? 'tcp' : clientTransport,
    security: securityMode,
    ...(securityMode === 'reality'
      ? {
          realitySettings: {
            serverNames: [realitySni],
            fingerprint,
          },
        }
      : securityMode === 'tls'
        ? {
            tlsSettings: {
              serverName: tlsSni,
              minVersion: '1.3',
              ...(tlsAlpn.length > 0 ? { alpn: tlsAlpn } : {}),
              ...(coreConfig.tls_reject_unknown_sni === true ? { rejectUnknownSni: true } : {}),
              certificates: [
                {
                  certificateFile:
                    typeof coreConfig.tls_cert_file === 'string'
                      ? coreConfig.tls_cert_file
                      : '/etc/ssl/certs/waygate.pem',
                  keyFile:
                    typeof coreConfig.tls_key_file === 'string'
                      ? coreConfig.tls_key_file
                      : '/etc/ssl/private/waygate.key',
                },
              ],
            },
          }
        : {}),
    ...(clientTransport === 'xhttp'
      ? {
          xhttpSettings: {
            ...(xhttpHost ? { host: xhttpHost } : {}),
            path: xhttpPath,
            mode: xhttpMode,
          },
        }
      : {}),
  };

  const namedInboundBlocks = renderMockNamedInboundBlocks(coreConfig, {
    realitySni,
    tlsSni,
    fingerprint,
  });

  const primaryInboundBlock =
    coreConfig.primary_inbound_enabled === false
      ? []
      : [
          {
            tag: 'client-in',
            ...(securityMode === 'none' ? { listen: noneListen } : {}),
            port: directPort,
            protocol: 'vless',
            streamSettings: clientStreamSettings,
          },
        ];

  return JSON.stringify(
    {
      log: { loglevel: 'warning' },
      inbounds: [
        ...primaryInboundBlock,
        ...namedInboundBlocks,
        {
          tag: 'transit-in',
          port: transitPort,
          protocol: 'vless',
          streamSettings: {
            network: transitTransport,
            security: 'reality',
          },
        },
      ],
      outbounds: [{ tag: 'direct', protocol: 'freedom' }],
    },
    null,
    2,
  );
}

export function buildMockNodeConfig(nodeId: number): Schemas['NodeConfigSnapshotDTO'] | null {
  const node = getMockNode(nodeId);
  if (!node) return null;
  if (!isMockNodeConfigured(node)) {
    return {
      node_id: node.id,
      core_type: 'none',
      config_mode: node.config_mode ?? 'managed',
      config_template: '',
      core_config: {},
      rendered_config: '',
      rendered_hash: '',
      deployed_config: '',
      deployed_hash: '',
      in_sync: true,
      secrets_masked: true,
    };
  }
  const coreType = node.core_type ?? 'xray';
  const rendered = renderMockCoreConfig(node, coreType, node.core_config ?? {});
  return {
    node_id: node.id,
    core_type: coreType,
    config_mode: node.config_mode ?? 'managed',
    config_template: node.config_mode === 'template' ? rendered : '',
    core_config: node.core_config ?? {},
    rendered_config: rendered,
    rendered_hash: node.last_config_hash,
    deployed_config: rendered,
    deployed_hash: node.last_config_hash,
    in_sync: node.last_error === '' && !isMockNodePending(node.id),
    secrets_masked: true,
  };
}

function buildMockQrSvg(): string {
  const size = 25;
  const grid = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const reserved = Array.from({ length: size }, () => Array<boolean>(size).fill(false));
  const setModule = (x: number, y: number, dark: boolean, lock = true) => {
    if (x < 0 || y < 0 || x >= size || y >= size) return;
    grid[y]![x] = dark;
    if (lock) reserved[y]![x] = true;
  };
  const drawFinder = (ox: number, oy: number) => {
    for (let dy = -1; dy <= 7; dy += 1) {
      for (let dx = -1; dx <= 7; dx += 1) {
        const inBox = dx >= 0 && dx <= 6 && dy >= 0 && dy <= 6;
        const border = dx === 0 || dx === 6 || dy === 0 || dy === 6;
        const center = dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4;
        setModule(ox + dx, oy + dy, inBox && (border || center));
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(size - 7, 0);
  drawFinder(0, size - 7);
  for (let i = 8; i < size - 8; i += 1) {
    setModule(i, 6, i % 2 === 0);
    setModule(6, i, i % 2 === 0);
  }
  for (let dy = -2; dy <= 2; dy += 1) {
    for (let dx = -2; dx <= 2; dx += 1) {
      const dark = Math.abs(dx) === 2 || Math.abs(dy) === 2 || (dx === 0 && dy === 0);
      setModule(18 + dx, 18 + dy, dark);
    }
  }
  let seed = 0x51a7c3d9;
  for (let y = 0; y < size; y += 1) {
    for (let x = 0; x < size; x += 1) {
      if (reserved[y]![x]) continue;
      seed = (seed * 1664525 + 1013904223) >>> 0;
      grid[y]![x] = ((seed >>> 24) ^ x ^ (y * 3)) % 2 === 0;
    }
  }
  const rects: string[] = [];
  for (let y = 0; y < size; y += 1) {
    for (let x = 0; x < size; x += 1) {
      if (grid[y]![x]) rects.push(`<rect x="${x + 2}" y="${y + 2}" width="1" height="1"/>`);
    }
  }
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size + 4} ${size + 4}" width="160" height="160" shape-rendering="crispEdges" role="img" aria-label="Subscription QR code"><rect width="${size + 4}" height="${size + 4}" fill="white"/><g fill="black">${rects.join('')}</g></svg>`;
}

export const MOCK_QR_SVG = buildMockQrSvg();

export { MOCK_SUB_PAGE_PREVIEW_HTML, buildMockSubPagePreviewHtml } from './subPagePreviewMock';
