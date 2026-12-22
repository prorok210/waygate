import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES } from '@/app/mocks/fixturesProviders';
import { XrayClientInboundsSection } from './XrayClientInboundsSection';

function InteractiveWrapper({
  initialConfig,
  savedConfig,
  node = MOCK_NODES[0]!,
  dnsZones = MOCK_CLOUDFLARE_ZONES,
  chains = MOCK_CHAINS,
}: {
  initialConfig: Record<string, unknown>;
  savedConfig?: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  dnsZones?: typeof MOCK_CLOUDFLARE_ZONES;
  chains?: Schemas['ChainDTO'][];
}) {
  const [cfg, setCfg] = useState<Record<string, unknown>>(initialConfig);
  return (
    <div className="mx-auto max-w-4xl rounded-lg border border-line-hairline bg-surface">
      <XrayClientInboundsSection
        node={node}
        dnsProvider={MOCK_PROVIDERS[1]}
        dnsZones={dnsZones}
        nodes={MOCK_NODES}
        chains={chains}
        coreConfig={cfg}
        savedCoreConfig={savedConfig}
        onChangeConfig={setCfg}
      />
    </div>
  );
}

const meta: Meta<typeof InteractiveWrapper> = {
  title: 'Nodes/XrayClientInboundsSection',
  component: InteractiveWrapper,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof InteractiveWrapper>;

const EMPTY_CFG = {
  client_transport: 'xhttp',
  transit_transport: 'xhttp',
  direct_port: 8443,
  transit_port: 8444,
};

const POPULATED_SAVED: Record<string, unknown> = MOCK_NODES[0]!.core_config ?? EMPTY_CFG;

export const PrimaryOnly: Story = {
  args: {
    initialConfig: EMPTY_CFG,
    savedConfig: EMPTY_CFG,
    chains: [],
  },
};

export const EditPrimaryDrawerInteractive: Story = {
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    await expect(within(drawer).getByLabelText(/Direct Port/i)).toBeVisible();
  },
};

export const PopulatedWithDraftAndBound: Story = {
  args: {
    initialConfig: {
      ...POPULATED_SAVED,
      client_inbounds: [
        ...((POPULATED_SAVED.client_inbounds as unknown[]) ?? []),
        {
          tag: 'grpc-alt',
          label: 'gRPC Fallback',
          enabled: true,
          port: 2083,
          transport: 'grpc',
          grpc_service_name: 'waygate-grpc',
          security_mode: 'reality',
          reality_sni: 'grpc.example.com',
          behind_sni_mux: false,
        },
        {
          tag: 'legacy-ws',
          label: 'Maintenance',
          enabled: false,
          port: 2087,
          transport: 'ws',
          security_mode: 'none',
          none_listen_addr: '127.0.0.1',
          cdn_host: 'legacy.example.com',
          cdn_port: 443,
          behind_sni_mux: false,
        },
      ],
    },
    savedConfig: POPULATED_SAVED,
  },
};

export const CreateDrawerInteractive: Story = {
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const addBtn = canvas.getByTestId('xray-add-inbound-btn');
    await userEvent.click(addBtn);
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(drawer).toBeVisible();
    const portInput = within(drawer).getByLabelText(/Listen Port/i) as HTMLInputElement;
    await expect(portInput.value).toBe('2083');
  },
};

export const EditBoundDrawerInteractive: Story = {
  args: {
    initialConfig: POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-vision-2443'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByLabelText(/Inbound Tag/i)).toBeDisabled();
    await userEvent.click(within(drawer).getByRole('switch', { name: /Inbound Enabled/i }));
    await expect(within(drawer).getByText(/de-direct-vision/)).toBeVisible();
  },
};

export const RussianLocale: Story = {
  globals: { locale: 'ru' },
  args: {
    initialConfig: PopulatedWithDraftAndBound.args?.initialConfig ?? POPULATED_SAVED,
    savedConfig: POPULATED_SAVED,
  },
};

export const ManagedAcmeTlsInteractive: Story = {
  args: {
    node: { ...MOCK_NODES[0]!, public_domain: 'edge.example.com', dns_provider_id: 2 },
    initialConfig: {
      client_transport: 'xhttp',
      transit_transport: 'xhttp',
      direct_port: 8443,
      transit_port: 8444,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'edge.example.com',
    },
    savedConfig: EMPTY_CFG,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByRole('combobox', { name: /ACME Challenge/i })).toBeVisible();
    await expect(within(drawer).getByTestId('xray-inbound-tls-acme-zone-picker')).toBeVisible();
    await expect(within(drawer).getByText('Issued certificate domain: edge.example.com')).toBeVisible();
  },
};

export const ManagedAcmeTlsRussianLocale: Story = {
  globals: { locale: 'ru' },
  args: ManagedAcmeTlsInteractive.args,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('xray-inbound-edit-primary'));
    const doc = within(document.body);
    const drawer = await doc.findByTestId('xray-inbound-drawer-form');
    await expect(within(drawer).getByTestId('xray-inbound-tls-acme-zone-picker')).toBeVisible();
    await expect(within(drawer).getByText('Выпускаемый домен сертификата: edge.example.com')).toBeVisible();
  },
};

export const ZeroInboundsExitOnly: Story = {
  args: {
    initialConfig: {
      ...EMPTY_CFG,
      primary_inbound_enabled: false,
    },
    savedConfig: {
      ...EMPTY_CFG,
      primary_inbound_enabled: false,
    },
    chains: [],
  },
};
