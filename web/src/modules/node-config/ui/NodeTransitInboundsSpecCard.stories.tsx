import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, within } from 'storybook/test';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { NodeTransitInboundsSpecCard } from './NodeTransitInboundsSpecCard';

const EXIT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 350,
  name: 'xray-exit-spec',
  core_type: 'xray',
  public_domain: 'exit.example.com',
  reality_sni: 'exit.example.com',
};

const BOUND_CHAIN: Schemas['ChainDTO'] = {
  ...MOCK_CHAINS[0]!,
  id: 950,
  name: 'sb-to-xray-vision',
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
      node_id: EXIT_NODE.id,
      node_name: EXIT_NODE.name,
      gateway_id: null,
      gateway_name: '',
      transit_family: 'ipv4',
      transit_inbound_tag: 'sb-vision-8445',
      fallback_transit_inbound_tag: '',
      transit_uuid: '',
    },
  ],
};

const meta: Meta<typeof NodeTransitInboundsSpecCard> = {
  title: 'Nodes/NodeTransitInboundsSpecCard',
  component: NodeTransitInboundsSpecCard,
  parameters: { layout: 'padded' },
};

export default meta;
type Story = StoryObj<typeof NodeTransitInboundsSpecCard>;

export const PopulatedXray: Story = {
  args: {
    coreKind: 'xray',
    node: EXIT_NODE,
    chains: [BOUND_CHAIN],
    coreConfig: {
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
        {
          tag: 'sb-grpc-8446',
          enabled: false,
          port: 8446,
          transport: 'grpc',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'grpc-tr.example.com',
        },
      ],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('xray-transit-inbounds-spec-list')).toBeVisible();
    await expect(canvas.getByText('sb-vision-8445')).toBeVisible();
    await expect(canvas.getByText(':8445')).toBeVisible();
  },
};

export const RussianLocale: Story = {
  ...PopulatedXray,
  globals: { locale: 'ru' },
};

export const SingboxWithAnytls: Story = {
  args: {
    coreKind: 'singbox',
    node: { ...EXIT_NODE, name: 'sb-exit-spec', core_type: 'singbox' },
    chains: [],
    coreConfig: {
      transit_inbounds: [
        {
          tag: 'anytls-8445',
          label: 'AnyTLS Transit',
          enabled: true,
          port: 8445,
          protocol: 'anytls',
          security_mode: 'tls',
          tls_cert_source: 'managed_acme',
          tls_sni: 'anytls-tr.example.com',
        },
      ],
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('singbox-transit-inbounds-spec-list')).toBeVisible();
    await expect(canvas.getByText('anytls-8445')).toBeVisible();
    await expect(canvas.getByText('anytls')).toBeVisible();
  },
};
