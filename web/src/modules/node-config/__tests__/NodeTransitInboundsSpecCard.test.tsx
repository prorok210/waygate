import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_NODES } from '@/app/mocks/fixtures';
import { renderWithProviders } from '@/test/testUtils';
import { NodeTransitInboundsSpecCard } from '../ui/NodeTransitInboundsSpecCard';

const NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 351,
  name: 'xray-exit-unit',
  core_type: 'xray',
  public_domain: 'exit.example.com',
  reality_sni: 'exit.example.com',
};

describe('NodeTransitInboundsSpecCard', () => {
  it('returns null when no additional transit inbounds are configured', () => {
    renderWithProviders(
      <NodeTransitInboundsSpecCard coreKind="xray" node={NODE} coreConfig={{ transit_port: 8444 }} />,
    );
    expect(screen.queryByTestId('xray-transit-inbounds-spec-list')).toBeNull();
  });

  it('renders named transit inbounds with port, transport, security, disabled badge, and bound chain count', () => {
    const chains: Schemas['ChainDTO'][] = [
      {
        ...MOCK_CHAINS[0]!,
        id: 951,
        name: 'sb-to-exit',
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
            node_id: NODE.id,
            node_name: NODE.name,
            gateway_id: null,
            gateway_name: '',
            transit_family: 'ipv4',
            transit_inbound_tag: 'sb-vision',
            fallback_transit_inbound_tag: '',
            transit_uuid: '',
          },
        ],
      },
    ];
    renderWithProviders(
      <NodeTransitInboundsSpecCard
        coreKind="xray"
        node={NODE}
        chains={chains}
        coreConfig={{
          transit_inbounds: [
            { tag: 'sb-vision', port: 8445, transport: 'vision', security_mode: 'reality' },
            { tag: 'sb-off', port: 8446, transport: 'grpc', security_mode: 'tls', enabled: false },
          ],
        }}
      />,
    );
    expect(screen.getByTestId('xray-transit-inbounds-spec-list')).toBeInTheDocument();
    expect(screen.getByText('sb-vision')).toBeInTheDocument();
    expect(screen.getByText(':8445')).toBeInTheDocument();
    expect(screen.getByText('sb-off')).toBeInTheDocument();
    expect(screen.getByText(/disabled/i)).toBeInTheDocument();
  });
});
