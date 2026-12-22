import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../../.storybook/preview';
import { MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES } from '@/app/mocks/fixturesProviders';
import { MOCK_SINGBOX_NODE } from '@/app/mocks/fixturesSingboxNode';
import type { Schemas } from '@/api/types';
import { SingboxInboundsSection } from './SingboxInboundsSection';

const baseSingboxNode: Schemas['NodeDTO'] = {
  ...MOCK_SINGBOX_NODE,
  public_domain: 'sb.example.com',
  dns_provider_id: 2,
  dns_provider_meta: { zone_id: 'zone-example-001', zone_name: 'example.com' },
};

const managedAcmeConfig: Record<string, unknown> = {
  transit_port: 8444,
  client_inbounds: [
    {
      tag: 'hy2-443',
      label: 'Hysteria2 ACME',
      enabled: true,
      protocol: 'hysteria2',
      port: 443,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'hy2.example.com',
    },
    {
      tag: 'anytls-9443',
      label: 'AnyTLS ALPN',
      enabled: true,
      protocol: 'anytls',
      port: 9443,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'tls_alpn01',
      tls_sni: 'any.example.com',
    },
    {
      tag: 'vless-custom',
      label: 'VLESS Custom PEM',
      enabled: true,
      protocol: 'vless',
      port: 10443,
      security_mode: 'tls',
      transport: 'ws',
      tls_cert_file: '/etc/sing-box/cert.pem',
      tls_key_file: '/etc/sing-box/key.pem',
      tls_sni: 'ws.example.com',
    },
  ],
};

function StatefulSingboxInbounds({
  initialConfig,
  node = baseSingboxNode,
}: {
  initialConfig: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
}) {
  const [cfg, setCfg] = useState(initialConfig);
  return (
    <div className="max-w-5xl rounded-lg border border-line-hairline bg-surface">
      <SingboxInboundsSection
        node={node}
        dnsProvider={node.dns_provider_id ? MOCK_PROVIDERS[1] : undefined}
        dnsZones={node.dns_provider_id ? MOCK_CLOUDFLARE_ZONES : []}
        coreConfig={cfg}
        savedCoreConfig={initialConfig}
        onChangeConfig={setCfg}
      />
    </div>
  );
}

const meta = preview.meta({
  title: 'Nodes/SingboxInboundsSection',
  component: SingboxInboundsSection,
  parameters: { layout: 'padded' },
  args: {
    node: baseSingboxNode,
    coreConfig: managedAcmeConfig,
    onChangeConfig: fn(),
  },
});

export const ManagedAcmeAndCustom = meta.story({
  render: () => <StatefulSingboxInbounds initialConfig={managedAcmeConfig} />,
});

export const ManagedAcmeMobile390 = meta.story({
  globals: { viewport: { value: 'mobile390', isRotated: false } },
  render: () => <StatefulSingboxInbounds initialConfig={managedAcmeConfig} />,
});

export const ManagedAcmeRussian = meta.story({
  globals: { locale: 'ru' },
  render: () => <StatefulSingboxInbounds initialConfig={managedAcmeConfig} />,
});

export const UnboundDnsProvider = meta.story({
  render: () => (
    <StatefulSingboxInbounds
      initialConfig={managedAcmeConfig}
      node={{ ...baseSingboxNode, dns_provider_id: null, dns_provider_meta: {} }}
    />
  ),
});
