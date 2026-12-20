import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { renderWithProviders, selectRadixOption } from '@/test/testUtils';
import type { ChainDraft } from '../model/chainDraft';
import { ChainMetadataForm } from '../ui/ChainMetadataForm';

const baseDraft: ChainDraft = {
  name: 'test-chain',
  label: '',
  entryPort: 0,
  clientInboundTag: '',
  egressMode: 'direct',
  gatewayId: null,
  enabled: true,
  hops: [
    {
      clientKey: 'h0',
      kind: 'node',
      nodeId: 1,
      gatewayId: null,
      transitFamily: 'ipv4',
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    },
  ],
};

describe('ChainMetadataForm client inbound progressive disclosure', () => {
  it('shows quiet default hint with link to node core editor when node has only 1 inbound', () => {
    const singleInboundNode = { ...MOCK_NODES[2]!, client_inbounds: undefined };
    renderWithProviders(
      <ChainMetadataForm
        draft={baseDraft}
        entryPortInput=""
        gateways={MOCK_GATEWAYS}
        terminatingNode={singleInboundNode}
        terminatingHopIdx={0}
        onNameBlur={vi.fn()}
        onNameChange={vi.fn()}
        onLabelChange={vi.fn()}
        onEntryPortChange={vi.fn()}
        onClientInboundTagChange={vi.fn()}
        onEnabledChange={vi.fn()}
        onEgressModeChange={vi.fn()}
        onGatewayChange={vi.fn()}
      />,
    );

    expect(screen.getByTestId('chain-client-inbound-default-hint')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Add inbound on node/i })).toHaveAttribute(
      'href',
      `/nodes/${singleInboundNode.id}/core/edit`,
    );
    expect(screen.getByLabelText(/Entry Port/i)).not.toBeDisabled();
    expect(screen.getByLabelText(/Entry Port/i)).toHaveAttribute('placeholder', '443');
  });

  it('renders Client Inbound select on multi-inbound node and disables Entry Port for direct named inbound', async () => {
    const user = userEvent.setup({ delay: null });
    const onTagChange = vi.fn();
    renderWithProviders(
      <ChainMetadataForm
        draft={{ ...baseDraft, clientInboundTag: 'vision-2443' }}
        entryPortInput=""
        gateways={MOCK_GATEWAYS}
        terminatingNode={MOCK_NODES[0]!}
        terminatingHopIdx={0}
        onNameBlur={vi.fn()}
        onNameChange={vi.fn()}
        onLabelChange={vi.fn()}
        onEntryPortChange={vi.fn()}
        onClientInboundTagChange={onTagChange}
        onEnabledChange={vi.fn()}
        onEgressModeChange={vi.fn()}
        onGatewayChange={vi.fn()}
      />,
    );

    const select = screen.getByLabelText(/Client Inbound/i);
    expect(select).toHaveTextContent(/vision-2443/);
    expect(screen.getByLabelText(/Entry Port/i)).toBeDisabled();
    expect(screen.getByLabelText(/Entry Port/i)).toHaveValue('2443');
    expect(screen.getByText(/Controlled by selected inbound \(:2443\)/i)).toBeInTheDocument();

    await selectRadixOption(user, select, 'cdn-ws');
    expect(onTagChange).toHaveBeenCalledWith('cdn-ws');
  });

  it('keeps Entry Port editable behind HAProxy relay with forwarding helper text', () => {
    renderWithProviders(
      <ChainMetadataForm
        draft={{ ...baseDraft, entryPort: 443, clientInboundTag: 'vision-2443' }}
        entryPortInput="443"
        gateways={MOCK_GATEWAYS}
        terminatingNode={MOCK_NODES[0]!}
        terminatingHopIdx={1}
        onNameBlur={vi.fn()}
        onNameChange={vi.fn()}
        onLabelChange={vi.fn()}
        onEntryPortChange={vi.fn()}
        onClientInboundTagChange={vi.fn()}
        onEnabledChange={vi.fn()}
        onEgressModeChange={vi.fn()}
        onGatewayChange={vi.fn()}
      />,
    );

    expect(screen.getByLabelText(/Entry Port/i)).not.toBeDisabled();
    expect(screen.getByText(/forwards to inbound :2443/i)).toBeInTheDocument();
  });
});
