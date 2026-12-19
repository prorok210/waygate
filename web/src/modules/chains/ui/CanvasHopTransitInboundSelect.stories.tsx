import { DndContext } from '@dnd-kit/core';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { NodeDTO } from '@/api/types';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import type { ChainDraft } from '../model/chainDraft';
import { analyzeChainDraft } from '../model/graphValidation';
import { ChainCanvas } from './ChainCanvas';

const SB_ENTRY: NodeDTO = {
  ...MOCK_NODES[0]!,
  id: 401,
  name: 'sb-entry-eu',
  core_type: 'singbox',
  public_ipv4: '198.51.100.41',
  public_ipv6: '2001:db8::41',
  wg_ip: '10.250.0.41',
  transit_port: 8444,
  transit_transport: 'vision',
  core_config: { transit_port: 8444, transit_transport: 'vision' },
  transit_inbounds: undefined,
};

const XRAY_EXIT_MULTI: NodeDTO = {
  ...MOCK_NODES[0]!,
  id: 402,
  name: 'xray-exit-us',
  core_type: 'xray',
  public_ipv4: '198.51.100.42',
  public_ipv6: '2001:db8::42',
  wg_ip: '10.250.0.42',
  transit_port: 8444,
  transit_transport: 'xhttp',
  core_config: { transit_port: 8444, transit_transport: 'xhttp' },
  transit_inbounds: [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'xhttp',
      security_mode: 'reality',
      listen_port: 8444,
      listen_scope: 'public',
      published_port: 8444,
      sni: 'exit.example.com',
      wire_tag_prefix: 'transit',
    },
    {
      tag: 'sb-vision-8445',
      label: 'sing-box Vision',
      is_default: false,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'vision',
      security_mode: 'reality',
      listen_port: 8445,
      listen_scope: 'public',
      published_port: 8445,
      sni: 'vision.example.com',
      wire_tag_prefix: 'transit-sb-vision-8445',
    },
  ],
};

const ALL_NODES = [SB_ENTRY, XRAY_EXIT_MULTI];

function renderCrossCore(transitInboundTag: string) {
  const draft: ChainDraft = {
    name: 'sb-to-xray-cross-core',
    label: 'sing-box → Xray',
    entryPort: 0,
    clientInboundTag: '',
    egressMode: 'direct',
    gatewayId: null,
    enabled: true,
    hops: [
      {
        clientKey: 'h0',
        kind: 'node',
        nodeId: SB_ENTRY.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        transitUuid: '',
      },
      {
        clientKey: 'h1',
        kind: 'node',
        nodeId: XRAY_EXIT_MULTI.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag,
        transitUuid: '',
      },
    ],
  };
  const analysis = analyzeChainDraft(draft, {
    nodes: ALL_NODES,
    gateways: MOCK_GATEWAYS,
    editingChainId: null,
  });

  return (
    <DndContext>
      <ChainCanvas
        draft={draft}
        analysis={analysis}
        nodes={ALL_NODES}
        gateways={MOCK_GATEWAYS}
        defaultContainerWidth={1040}
        draggingHopIdx={null}
        isDragging={false}
        dropSlot={null}
        dropCardIdx={null}
        onAddHop={fn()}
        onHopChange={fn()}
        onMoveLeft={fn()}
        onMoveRight={fn()}
        onRemoveHop={fn()}
      />
    </DndContext>
  );
}

const meta = preview.meta({
  title: 'Chains/ChainCanvasTransitInbound',
  component: ChainCanvas,
  render: () => renderCrossCore('sb-vision-8445'),
});

export const CompatibleNamedTransit = meta.story({
  render: () => renderCrossCore('sb-vision-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
});

export const IncompatiblePrimaryXhttpError = meta.story({
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /xhttp/i.test(el.textContent ?? ''))).toBe(true);
  },
});

export const MissingTagError = meta.story({
  render: () => renderCrossCore('removed-tag'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /removed-tag/i.test(el.textContent ?? ''))).toBe(true);
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => renderCrossCore('sb-vision-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
  },
});
