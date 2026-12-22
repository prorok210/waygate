import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES } from '@/app/mocks/fixturesProviders';
import { TransitInboundsSection } from './TransitInboundsSection';

const XRAY_EXIT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 301,
  name: 'xray-exit-multi',
  core_type: 'xray',
  public_domain: 'exit.example.com',
  reality_sni: 'exit.example.com',
  transit_port: 8444,
  transit_transport: 'xhttp',
};

const BOUND_CHAIN: Schemas['ChainDTO'] = {
  ...MOCK_CHAINS[0]!,
  id: 901,
  name: 'sb-to-xray-vision',
  label: 'sing-box → Xray Vision',
  hops: [
    {
      id: 1,
      hop_order: 0,
      kind: 'node',
      node_id: 1,
      node_name: 'sb-entry',
      gateway_id: null,
      gateway_name: '',
      transit_family: 'ipv4',
      transit_inbound_tag: '',
      fallback_transit_inbound_tag: '',
      transit_uuid: '',
    },
    {
      id: 2,
      hop_order: 1,
      kind: 'node',
      node_id: XRAY_EXIT_NODE.id,
      node_name: XRAY_EXIT_NODE.name,
      gateway_id: null,
      gateway_name: '',
      transit_family: 'ipv4',
      transit_inbound_tag: 'sb-vision-8445',
      fallback_transit_inbound_tag: '',
      transit_uuid: '',
    },
  ],
};

function InteractiveWrapper({
  coreKind = 'xray',
  initialConfig,
  savedConfig,
  node = XRAY_EXIT_NODE,
  chains = [BOUND_CHAIN],
}: {
  coreKind?: 'xray' | 'singbox';
  initialConfig: Record<string, unknown>;
  savedConfig?: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  chains?: Schemas['ChainDTO'][];
}) {
  const [cfg, setCfg] = useState<Record<string, unknown>>(initialConfig);
  return (
    <div className="mx-auto max-w-4xl rounded-lg border border-line-hairline bg-surface">
      <TransitInboundsSection
        coreKind={coreKind}
        node={node}
        dnsZones={MOCK_CLOUDFLARE_ZONES}
        chains={chains}
        coreConfig={cfg}
        savedCoreConfig={savedConfig}
        onChangeConfig={setCfg}
      />
    </div>
  );
}

const meta: Meta<typeof InteractiveWrapper> = {
  title: 'Nodes/TransitInboundsSection',
  component: InteractiveWrapper,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof InteractiveWrapper>;

const XRAY_SAVED: Record<string, unknown> = {
  transit_transport: 'xhttp',
  transit_port: 8444,
  transit_inbounds: [
    {
      tag: 'sb-vision-8445',
      label: 'sing-box Vision',
      enabled: true,
      port: 8445,
      transport: 'vision',
      security_mode: 'reality',
      reality_sni: 'vision.example.com',
    },
  ],
};

export const Empty: Story = {
  args: {
    initialConfig: { transit_transport: 'xhttp', transit_port: 8444 },
    savedConfig: { transit_transport: 'xhttp', transit_port: 8444 },
    chains: [],
  },
};

export const XrayBoundAndStagedTlsAcme: Story = {
  args: {
    initialConfig: {
      ...XRAY_SAVED,
      transit_inbounds: [
        ...(XRAY_SAVED.transit_inbounds as unknown[]),
        {
          tag: 'sb-grpc-8446',
          label: 'sing-box gRPC ACME',
          enabled: true,
          port: 8446,
          transport: 'grpc',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'grpc-tr.example.com',
          tls_alpn: ['h2'],
        },
      ],
    },
    savedConfig: XRAY_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('xray-transit-inbound-delete-sb-vision-8445')).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await expect(canvas.getByTestId('xray-transit-inbound-row-sb-grpc-8446')).toBeVisible();
  },
};

export const SingboxWithCreateDrawer: Story = {
  args: {
    coreKind: 'singbox',
    node: { ...XRAY_EXIT_NODE, core_type: 'singbox' },
    initialConfig: {
      transit_port: 8444,
      transit_inbounds: [
        {
          tag: 'alt-grpc',
          label: 'Backup gRPC',
          enabled: true,
          port: 8445,
          protocol: 'vless',
          transport: 'grpc',
          security_mode: 'reality',
          reality_sni: 'alt.example.com',
        },
        {
          tag: 'anytls-8446',
          label: 'AnyTLS Transit',
          enabled: true,
          port: 8446,
          protocol: 'anytls',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'anytls-tr.example.com',
          padding_scheme: ['stop=8', '0=30-30'],
          idle_session_check_interval: '30s',
          idle_session_timeout: '45s',
          min_idle_session: 2,
        },
      ],
    },
    savedConfig: { transit_port: 8444 },
    chains: [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('singbox-transit-inbound-row-anytls-8446')).toHaveTextContent(/anytls/i);
    await userEvent.click(canvas.getByTestId('singbox-add-transit-inbound-btn'));
    const doc = within(document.body);
    await expect(await doc.findByTestId('transit-inbound-drawer-form')).toBeVisible();
  },
};

export const DrawerValidationErrors: Story = {
  args: {
    initialConfig: XRAY_SAVED,
    savedConfig: XRAY_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-add-transit-inbound-btn'));
    const doc = within(document.body);
    const form = await doc.findByTestId('transit-inbound-drawer-form');
    await userEvent.type(within(form).getByTestId('transit-inbound-tag-input'), 'alt-v4');
    await userEvent.click(doc.getByTestId('transit-inbound-drawer-apply-btn'));
    await expect(within(form).getByText(/reserved/i)).toBeVisible();
  },
};

export const RussianLocale: Story = {
  ...XrayBoundAndStagedTlsAcme,
  globals: { locale: 'ru' },
};

export const MobileViewport: Story = {
  ...XrayBoundAndStagedTlsAcme,
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
};
