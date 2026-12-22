import { DndContext } from '@dnd-kit/core';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_CHAINS, MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import { type ChainDraft, draftFromChain } from '../model/chainDraft';
import { analyzeChainDraft } from '../model/graphValidation';
import { ChainCanvas, type ChainCanvasProps } from './ChainCanvas';

const HAPROXY_CUSTOM_DEFAULT_NODE: Schemas['NodeDTO'] = {
  ...MOCK_NODES[1]!,
  id: 20,
  name: 'edge-ha-8443',
  core_type: 'haproxy',
  core_config: {
    ...(MOCK_NODES[1]!.core_config ?? {}),
    default_listen_port: 8443,
  },
};

const ALL_NODES = [...MOCK_NODES, HAPROXY_CUSTOM_DEFAULT_NODE];

const HAPROXY_AUTO_DRAFT: ChainDraft = {
  ...draftFromChain(MOCK_CHAINS[0]!),
  name: 'eu-ha-auto-8443',
  entryPort: 0,
  hops: [
    {
      clientKey: 'h1',
      kind: 'node',
      nodeId: 20,
      gatewayId: null,
      transitFamily: 'wg0',
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    },
    {
      clientKey: 'h2',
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

const INVALID_DRAFT: ChainDraft = {
  ...draftFromChain(MOCK_CHAINS[1]!),
  name: 'missing-hop-target',
  entryPort: 0,
  egressMode: 'direct',
  gatewayId: null,
  hops: [
    {
      clientKey: 'h1',
      kind: 'node',
      nodeId: 20,
      gatewayId: null,
      transitFamily: 'wg0',
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    },
    {
      clientKey: 'h2',
      kind: 'node',
      nodeId: null,
      gatewayId: null,
      transitFamily: 'ipv4',
      transitInboundTag: '',
      fallbackTransitInboundTag: '',
      transitUuid: '',
    },
  ],
};

function renderCanvasWithDraft(draft: ChainDraft, overrides: Partial<ChainCanvasProps> = {}) {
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
        {...overrides}
      />
    </DndContext>
  );
}

const meta = preview.meta({
  title: 'Chains/ChainCanvas',
  component: ChainCanvas,
  render: () => renderCanvasWithDraft(draftFromChain(MOCK_CHAINS[0]!)),
});

export const HaproxyCustomDefaultEntryZero = meta.story({
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :8443');
    await expect(entryNode.textContent).toContain('(default)');
    await expect(entryNode.textContent).not.toMatch(/:Auto\b/i);
  },
});

export const ExplicitCustomPort = meta.story({
  render: () =>
    renderCanvasWithDraft({
      ...draftFromChain(MOCK_CHAINS[1]!),
      clientInboundTag: '',
      entryPort: 10443,
    }),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :10443');
    await expect(entryNode.textContent).not.toContain('default');
  },
});

export const NamedInboundDirect = meta.story({
  render: () => renderCanvasWithDraft(draftFromChain(MOCK_CHAINS[1]!)),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Clients :2443');
    await expect(canvas.getByTestId('canvas-hop-inbound-0')).toHaveTextContent('vision-2443');
  },
});

export const ValidationErrorNoTermination = meta.story({
  render: () => renderCanvasWithDraft(INVALID_DRAFT),
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () => renderCanvasWithDraft(HAPROXY_AUTO_DRAFT),
  play: async ({ canvas }) => {
    const entryNode = canvas.getByTestId('canvas-entry-node');
    await expect(entryNode.textContent).toContain('Клиенты :8443');
    await expect(entryNode.textContent).toContain('(по умолч.)');
  },
});
