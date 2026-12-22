import type { Schemas } from '@/api/types';

const SAMPLE_PREVIEW_UUID = '00000000-0000-4000-8000-000000000001';

function asStr(v: unknown, fallback = ''): string {
  return typeof v === 'string' ? v : fallback;
}

function asPosInt(v: unknown, fallback: number): number {
  return typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.trunc(v) : fallback;
}

function asStrArr(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((i): i is string => typeof i === 'string' && i.length > 0) : [];
}

function asRec(v: unknown): Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {};
}

function buildMockDownloadSettings(
  coreConfig: Record<string, unknown>,
  node: Schemas['NodeDTO'],
  allNodes: readonly Schemas['NodeDTO'][],
): Record<string, unknown> | undefined {
  const dl = asRec(coreConfig.xhttp_download);
  if (dl.enabled !== true) return undefined;

  const targetMode = asStr(dl.target_mode, 'explicit');
  const dlPath = asStr(dl.xhttp_path) || asStr(coreConfig.xhttp_path, '/xhttp');
  const dlMode = asStr(dl.xhttp_mode, 'auto');
  const dlHost = asStr(dl.xhttp_host);
  const fp = asStr(dl.fingerprint) || asStr(coreConfig.client_fingerprint, 'firefox');
  const alpn = asStrArr(dl.alpn);

  let address = asStr(dl.address).trim();
  let port = asPosInt(dl.port, 443);
  let sec = asStr(dl.security, 'tls');
  let sni = asStr(dl.sni);
  let pubKey = asStr(dl.reality_public_key) || node.reality_public_key || 'example-pubkey';
  let shortId = asStr(dl.reality_short_id) || node.reality_short_id || '01020304';

  if (targetMode === 'node') {
    const targetId = typeof dl.node_id === 'number' ? dl.node_id : 0;
    const target = allNodes.find((n) => n.id === targetId);
    if (!target || !target.enabled) return undefined;
    const tCfg = asRec(target.core_config);
    address = asStr(tCfg.cdn_host) || target.public_domain || target.public_ipv4 || target.public_ipv6 || '';
    if (!address) return undefined;
    port = asPosInt(dl.port, asPosInt(tCfg.cdn_port, 443));
    const tSecMode = asStr(tCfg.security_mode, 'reality');
    sec = asStr(dl.security) || (tSecMode === 'tls' || tSecMode === 'none' ? 'tls' : 'reality');
    sni =
      asStr(dl.sni) ||
      (sec === 'tls'
        ? asStr(tCfg.tls_sni) || target.public_domain || address
        : target.reality_sni || node.reality_sni || 'edge.example.com');
    pubKey = asStr(dl.reality_public_key) || target.reality_public_key || pubKey;
    shortId = asStr(dl.reality_short_id) || target.reality_short_id || shortId;
  } else {
    if (!address) return undefined;
    sni = sni || (sec === 'tls' ? address : node.reality_sni || 'edge.example.com');
  }

  const xhttpSettings: Record<string, unknown> = { path: dlPath, mode: dlMode };
  if (dlHost) xhttpSettings.host = dlHost;

  const ds: Record<string, unknown> = {
    address,
    port,
    network: 'xhttp',
    security: sec,
    xhttpSettings,
  };
  if (sec === 'tls') {
    ds.tlsSettings = {
      serverName: sni,
      fingerprint: fp,
      ...(alpn.length > 0 ? { alpn } : {}),
    };
  } else {
    ds.realitySettings = {
      show: false,
      serverName: sni,
      fingerprint: fp,
      publicKey: pubKey,
      shortId,
      spiderX: asStr(dl.reality_spider_x, '/'),
    };
  }
  return ds;
}

export function buildMockNodeSubscriptionPreviews(
  node: Schemas['NodeDTO'],
  coreType: string,
  configMode: string,
  coreConfig: Record<string, unknown>,
  allNodes: readonly Schemas['NodeDTO'][],
  chains: readonly Schemas['ChainDTO'][] = [],
): Schemas['NodeSubscriptionPreviewsDTO'] | undefined {
  if (configMode === 'raw') return undefined;
  if (coreType === 'singbox') {
    const inbounds = Array.isArray(coreConfig.client_inbounds) ? coreConfig.client_inbounds : [];
    const host = node.public_domain || node.public_ipv4 || node.public_ipv6 || '198.51.100.10';
    const uris: string[] = [];
    const outbounds: Record<string, unknown>[] = [];
    const clashLines: string[] = ['proxies:'];
    for (const rawIb of inbounds) {
      if (typeof rawIb !== 'object' || rawIb === null) continue;
      const ib = rawIb as Record<string, unknown>;
      if (ib.enabled === false) continue;
      const proto = asStr(ib.protocol, 'hysteria2');
      const port = asPosInt(ib.port, 8443);
      const sni = asStr(ib.tls_sni) || asStr(ib.reality_sni) || host;
      const tag = asStr(ib.tag, proto);
      if (proto === 'hysteria2') {
        uris.push(`hysteria2://${SAMPLE_PREVIEW_UUID}@${host}:${port}?sni=${sni}#${encodeURIComponent(tag)}`);
      } else if (proto === 'tuic') {
        uris.push(
          `tuic://${SAMPLE_PREVIEW_UUID}:${SAMPLE_PREVIEW_UUID}@${host}:${port}?sni=${sni}#${encodeURIComponent(tag)}`,
        );
      } else if (proto === 'anytls') {
        uris.push(`anytls://${SAMPLE_PREVIEW_UUID}@${host}:${port}?sni=${sni}#${encodeURIComponent(tag)}`);
      } else {
        uris.push(
          `vless://${SAMPLE_PREVIEW_UUID}@${host}:${port}?security=reality&sni=${sni}#${encodeURIComponent(tag)}`,
        );
      }
      outbounds.push({ type: proto, tag, server: host, server_port: port });
      clashLines.push(
        `  - name: "${tag}"`,
        `    type: "${proto}"`,
        `    server: "${host}"`,
        `    port: ${port}`,
      );
    }
    return {
      vless: uris.join('\n'),
      clash: uris.length > 0 ? clashLines.join('\n') : '',
      singbox: uris.length > 0 ? JSON.stringify({ outbounds }, null, 2) : '',
      xray: '',
      endpoints_count: uris.length,
      synthetic: true,
    };
  }
  if (coreType !== 'xray') return undefined;
  if (
    coreConfig.primary_inbound_enabled === false &&
    (!Array.isArray(coreConfig.client_inbounds) || coreConfig.client_inbounds.length === 0)
  ) {
    return {
      vless: '',
      clash: '',
      singbox: '',
      xray: '',
      endpoints_count: 0,
      synthetic: false,
    };
  }

  const secMode = asStr(coreConfig.security_mode, 'reality');
  const transport = asStr(coreConfig.client_transport, node.client_transport || 'xhttp');
  const cdnHost = asStr(coreConfig.cdn_host).trim();
  const cdnPort = asPosInt(coreConfig.cdn_port, 443);
  const pubDomain = (node.public_domain ?? '').trim();

  if (secMode === 'none' && !cdnHost && !pubDomain) {
    return {
      vless: '',
      clash: '',
      singbox: '',
      xray: '',
      endpoints_count: 0,
      synthetic: true,
    };
  }

  const host =
    secMode === 'none'
      ? cdnHost || pubDomain
      : cdnHost || pubDomain || node.public_ipv4 || node.public_ipv6 || '198.51.100.10';
  const port = secMode === 'none' ? cdnPort : asPosInt(coreConfig.cdn_port, 443);
  const publishedSec = secMode === 'reality' ? 'reality' : 'tls';
  const fp = asStr(coreConfig.client_fingerprint, 'firefox');
  const sni =
    publishedSec === 'reality'
      ? asStr(coreConfig.reality_sni, node.reality_sni || 'edge.example.com')
      : asStr(coreConfig.tls_sni) || pubDomain || host;
  const alpn = asStrArr(coreConfig.tls_alpn);
  const xhttpPath = asStr(coreConfig.xhttp_path, '/xhttp');
  const xhttpMode = asStr(coreConfig.xhttp_mode, 'stream-one');
  const xhttpHost = asStr(coreConfig.xhttp_host) || (cdnHost && cdnHost !== sni ? sni : '');
  const downloadSettings =
    transport === 'xhttp' ? buildMockDownloadSettings(coreConfig, node, allNodes) : undefined;

  const params = new URLSearchParams({
    encryption: 'none',
    security: publishedSec,
    sni,
    fp,
  });
  if (transport === 'vision') {
    params.set('flow', 'xtls-rprx-vision');
    params.set('type', 'tcp');
  } else {
    params.set('type', transport);
  }
  if (publishedSec === 'reality') {
    params.set('pbk', node.reality_public_key || 'example-public-key');
    params.set('sid', node.reality_short_id || '01020304');
    params.set('spx', asStr(coreConfig.spider_x, '/'));
  }
  if (alpn.length > 0) params.set('alpn', alpn.join(','));
  if (transport === 'xhttp') {
    if (xhttpHost) params.set('host', xhttpHost);
    params.set('mode', xhttpMode);
    params.set('path', xhttpPath);
    const extra: Record<string, unknown> = {
      xPaddingBytes: asStr(coreConfig.x_padding_bytes, '100-1000'),
      ...(downloadSettings ? { downloadSettings } : {}),
    };
    params.set('extra', JSON.stringify(extra));
  }

  const label = node.name;
  const vlessUri = `vless://${SAMPLE_PREVIEW_UUID}@${host}:${port}?${params.toString()}#${encodeURIComponent(label)}`;

  const clashLines = [
    'proxies:',
    `  - name: "${label}"`,
    '    type: "vless"',
    `    server: "${host}"`,
    `    port: ${port}`,
    `    uuid: "${SAMPLE_PREVIEW_UUID}"`,
    `    network: "${transport === 'vision' ? 'tcp' : transport}"`,
    ...(transport === 'vision' ? ['    flow: "xtls-rprx-vision"'] : []),
    '    tls: true',
    '    udp: true',
    `    servername: "${sni}"`,
    `    client-fingerprint: "${fp}"`,
    ...(alpn.length > 0 ? ['    alpn:', ...alpn.map((a) => `      - "${a}"`)] : []),
    ...(publishedSec === 'reality'
      ? [
          '    reality-opts:',
          `      public-key: "${node.reality_public_key || 'example-public-key'}"`,
          `      short-id: "${node.reality_short_id || '01020304'}"`,
        ]
      : []),
    ...(transport === 'xhttp'
      ? [
          '    xhttp-opts:',
          `      path: "${xhttpPath}"`,
          `      mode: "${xhttpMode}"`,
          ...(xhttpHost ? [`      host: "${xhttpHost}"`] : []),
          ...(downloadSettings
            ? [
                '      download-settings:',
                `        address: "${String(downloadSettings.address)}"`,
                `        port: ${String(downloadSettings.port)}`,
                `        security: "${String(downloadSettings.security)}"`,
              ]
            : []),
        ]
      : []),
  ];

  const singboxObj = {
    outbounds: [
      {
        type: 'vless',
        tag: label,
        server: host,
        server_port: port,
        uuid: SAMPLE_PREVIEW_UUID,
        tls: {
          enabled: true,
          server_name: sni,
          ...(alpn.length > 0 ? { alpn } : {}),
          utls: { enabled: true, fingerprint: fp },
          ...(publishedSec === 'reality'
            ? {
                reality: {
                  enabled: true,
                  public_key: node.reality_public_key || 'example-public-key',
                  short_id: node.reality_short_id || '01020304',
                },
              }
            : {}),
        },
      },
    ],
  };

  const xrayObj = {
    outbounds: [
      {
        tag: label,
        protocol: 'vless',
        settings: {
          vnext: [
            {
              address: host,
              port,
              users: [
                {
                  id: SAMPLE_PREVIEW_UUID,
                  encryption: 'none',
                  ...(transport === 'vision' ? { flow: 'xtls-rprx-vision' } : {}),
                },
              ],
            },
          ],
        },
        streamSettings: {
          network: transport === 'vision' ? 'tcp' : transport,
          security: publishedSec,
          ...(publishedSec === 'tls'
            ? { tlsSettings: { serverName: sni, fingerprint: fp, ...(alpn.length > 0 ? { alpn } : {}) } }
            : {
                realitySettings: {
                  serverName: sni,
                  fingerprint: fp,
                  publicKey: node.reality_public_key || 'example-public-key',
                  shortId: node.reality_short_id || '01020304',
                  spiderX: asStr(coreConfig.spider_x, '/'),
                },
              }),
          ...(transport === 'xhttp'
            ? {
                xhttpSettings: {
                  path: xhttpPath,
                  mode: xhttpMode,
                  ...(xhttpHost ? { host: xhttpHost } : {}),
                  extra: {
                    xPaddingBytes: asStr(coreConfig.x_padding_bytes, '100-1000'),
                    ...(downloadSettings ? { downloadSettings } : {}),
                  },
                },
              }
            : {}),
        },
      },
    ],
  };

  const boundTags = new Set<string>();
  const nodesById = new Map(allNodes.map((n) => [n.id, n]));
  for (const chain of chains) {
    if (!chain.enabled || chain.egress_mode === 'blackhole') continue;
    const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
    const termHop = sorted.find((h) => {
      if (h.kind !== 'node' || h.node_id === null) return false;
      const n = nodesById.get(h.node_id);
      return n && n.core_type !== 'haproxy' && n.core_type !== 'none';
    });
    if (termHop?.node_id === node.id) {
      boundTags.add((chain.client_inbound_tag ?? '').trim());
    }
  }

  const extraInbounds = Array.isArray(coreConfig.client_inbounds)
    ? coreConfig.client_inbounds.filter(
        (item): item is Record<string, unknown> =>
          typeof item === 'object' &&
          item !== null &&
          !Array.isArray(item) &&
          (item as Record<string, unknown>).enabled !== false &&
          typeof (item as Record<string, unknown>).tag === 'string' &&
          String((item as Record<string, unknown>).tag).trim() !== '',
      )
    : [];

  const syntheticInbounds: string[] = [];
  if (!boundTags.has('')) syntheticInbounds.push('');
  const vlessLines = [vlessUri];
  for (const ib of extraInbounds) {
    const ibTag = asStr(ib.tag).trim().toLowerCase();
    if (!boundTags.has(ibTag)) syntheticInbounds.push(ibTag);
    const ibSecMode = asStr(ib.security_mode, 'reality');
    const ibPubSec = ibSecMode === 'reality' ? 'reality' : 'tls';
    const ibTransport = asStr(ib.transport, 'xhttp');
    const ibCdnHost = asStr(ib.cdn_host).trim();
    const ibHost = ibCdnHost || pubDomain || node.public_ipv4 || host;
    const ibPort = asPosInt(ib.cdn_port, asPosInt(ib.port, 443));
    const ibSni =
      ibPubSec === 'reality' ? asStr(ib.reality_sni, sni) : asStr(ib.tls_sni) || pubDomain || ibHost;
    const ibParams = new URLSearchParams({
      encryption: 'none',
      security: ibPubSec,
      sni: ibSni,
      fp: asStr(ib.client_fingerprint, fp),
      type: ibTransport === 'vision' ? 'tcp' : ibTransport,
    });
    if (ibTransport === 'vision') ibParams.set('flow', 'xtls-rprx-vision');
    if (ibPubSec === 'reality') {
      ibParams.set('pbk', node.reality_public_key || 'example-public-key');
      ibParams.set('sid', node.reality_short_id || '01020304');
    }
    if (ibTransport === 'ws') ibParams.set('path', asStr(ib.ws_path, '/ws'));
    const ibLabel = `${node.name} [${ibTag}]`;
    vlessLines.push(
      `vless://${SAMPLE_PREVIEW_UUID}@${ibHost}:${ibPort}?${ibParams.toString()}#${encodeURIComponent(ibLabel)}`,
    );
    clashLines.push(
      `  - name: "${ibLabel}"`,
      '    type: "vless"',
      `    server: "${ibHost}"`,
      `    port: ${ibPort}`,
      `    uuid: "${SAMPLE_PREVIEW_UUID}"`,
      `    network: "${ibTransport === 'vision' ? 'tcp' : ibTransport}"`,
      ...(ibTransport === 'vision' ? ['    flow: "xtls-rprx-vision"'] : []),
      '    tls: true',
      `    servername: "${ibSni}"`,
    );
  }

  return {
    vless: vlessLines.join('\n'),
    clash: clashLines.join('\n') + '\n',
    singbox: JSON.stringify(singboxObj, null, 2) + '\n',
    xray: JSON.stringify(xrayObj, null, 2) + '\n',
    endpoints_count: vlessLines.length,
    synthetic: syntheticInbounds.length > 0,
    ...(syntheticInbounds.length > 0 ? { synthetic_inbounds: syntheticInbounds } : {}),
  };
}
