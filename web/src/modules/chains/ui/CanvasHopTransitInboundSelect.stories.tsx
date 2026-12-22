import { DndContext } from '@dnd-kit/core';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_GATEWAYS, MOCK_NODES } from '@/app/mocks/fixtures';
import type { ChainDraft } from '../model/chainDraft';
import { analyzeChainDraft } from '../model/graphValidation';
import { ChainCanvas } from './ChainCanvas';

const SB_ENTRY: Schemas['NodeDTO'] = {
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

const XRAY_EXIT_MULTI: Schemas['NodeDTO'] = {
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

const XRAY_EXIT_WITH_BACKUP: Schemas['NodeDTO'] = {
  ...XRAY_EXIT_MULTI,
  id: 404,
  name: 'xray-exit-backup-us',
  transit_inbounds: [
    ...XRAY_EXIT_MULTI.transit_inbounds!,
    {
      tag: 'sb-grpc-8446',
      label: 'sing-box gRPC',
      is_default: false,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'grpc',
      security_mode: 'reality',
      listen_port: 8446,
      listen_scope: 'public',
      published_port: 8446,
      sni: 'grpc.example.com',
      wire_tag_prefix: 'transit-sb-grpc-8446',
    },
  ],
};

const XRAY_EXIT_XHTTP_ONLY: Schemas['NodeDTO'] = {
  ...MOCK_NODES[0]!,
  id: 403,
  name: 'xray-exit-xhttp-only',
  core_type: 'xray',
  public_ipv4: '198.51.100.43',
  public_ipv6: '2001:db8::43',
  wg_ip: '10.250.0.43',
  transit_port: 8444,
  transit_transport: 'xhttp',
  core_config: { transit_port: 8444, transit_transport: 'xhttp' },
  transit_inbounds: undefined,
};

const ALL_NODES = [SB_ENTRY, XRAY_EXIT_MULTI, XRAY_EXIT_WITH_BACKUP, XRAY_EXIT_XHTTP_ONLY];

function renderCrossCore(
  transitInboundTag: string,
  targetNode: Schemas['NodeDTO'] = XRAY_EXIT_MULTI,
  options: {
    fallbackTransitInboundTag?: string;
    onCreateCompatibleTransit?: (nodeId: number) => void;
    creatingTransitNodeId?: number | null;
  } = {},
) {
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
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
      {
        clientKey: 'h1',
        kind: 'node',
        nodeId: targetNode.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag,
        fallbackTransitInboundTag: options.fallbackTransitInboundTag ?? '',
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
        creatingTransitNodeId={options.creatingTransitNodeId ?? null}
        onAddHop={fn()}
        onHopChange={fn()}
        onMoveLeft={fn()}
        onMoveRight={fn()}
        onRemoveHop={fn()}
        onCreateCompatibleTransit={options.onCreateCompatibleTransit}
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

export const AutoModeResolvedCompatible = meta.story({
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toHaveTextContent(
      /sb-vision-8445/,
    );
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
});

export const NoCompatibleTransitCreateAction = meta.story({
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /xhttp/i.test(el.textContent ?? ''))).toBe(true);
  },
});

export const CreatingCompatibleTransitLoading = meta.story({
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
      creatingTransitNodeId: XRAY_EXIT_XHTTP_ONLY.id,
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeDisabled();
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
  render: () => renderCrossCore(''),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-transit-inbound-auto-resolved-1')).toBeVisible();
  },
});

export const RussianLocaleCreateAction = meta.story({
  globals: { locale: 'ru' },
  render: () =>
    renderCrossCore('', XRAY_EXIT_XHTTP_ONLY, {
      onCreateCompatibleTransit: fn(),
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-create-compatible-transit-1')).toBeVisible();
  },
});

export const BackupTransitSelected = meta.story({
  render: () =>
    renderCrossCore('sb-grpc-8446', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'sb-vision-8445',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toHaveTextContent(/sb-vision-8445/);
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
});

export const BackupTransitMissingError = meta.story({
  render: () =>
    renderCrossCore('sb-grpc-8446', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'removed-backup',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /removed-backup/i.test(el.textContent ?? ''))).toBe(true);
  },
});

export const BackupTransitRussianLocale = meta.story({
  globals: { locale: 'ru' },
  render: () =>
    renderCrossCore('', XRAY_EXIT_WITH_BACKUP, {
      fallbackTransitInboundTag: 'sb-vision-8445',
    }),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toBeVisible();
    await expect(canvas.getByTestId('hop-fallback-transit-inbound-1')).toHaveTextContent(/sb-vision-8445/);
  },
});

const SB_EXIT_ANYTLS: Schemas['NodeDTO'] = {
  ...SB_ENTRY,
  id: 405,
  name: 'sb-exit-anytls',
  public_ipv4: '198.51.100.45',
  transit_inbounds: [
    {
      tag: '',
      is_default: true,
      enabled: true,
      protocol: 'vless',
      network: 'tcp',
      transport: 'vision',
      security_mode: 'reality',
      listen_port: 8444,
      listen_scope: 'public',
      published_port: 8444,
      wire_tag_prefix: 'transit',
    },
    {
      tag: 'anytls-8445',
      label: 'AnyTLS TLS',
      is_default: false,
      enabled: true,
      protocol: 'anytls',
      network: 'tcp',
      transport: 'anytls',
      security_mode: 'tls',
      listen_port: 8445,
      listen_scope: 'public',
      published_port: 8445,
      sni: 'anytls.example.com',
      wire_tag_prefix: 'transit-anytls-8445',
    },
  ],
};

function renderEdge(prev: Schemas['NodeDTO'], next: Schemas['NodeDTO'], transitInboundTag: string) {
  const nodes = [prev, next];
  const draft: ChainDraft = {
    name: 'anytls-edge-story',
    label: 'AnyTLS edge',
    entryPort: 0,
    clientInboundTag: '',
    egressMode: 'direct',
    gatewayId: null,
    enabled: true,
    hops: [
      {
        clientKey: 'h0',
        kind: 'node',
        nodeId: prev.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag: '',
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
      {
        clientKey: 'h1',
        kind: 'node',
        nodeId: next.id,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitInboundTag,
        fallbackTransitInboundTag: '',
        transitUuid: '',
      },
    ],
  };
  const analysis = analyzeChainDraft(draft, { nodes, gateways: MOCK_GATEWAYS, editingChainId: null });
  return (
    <DndContext>
      <ChainCanvas
        draft={draft}
        analysis={analysis}
        nodes={nodes}
        gateways={MOCK_GATEWAYS}
        defaultContainerWidth={1040}
        draggingHopIdx={null}
        isDragging={false}
        dropSlot={null}
        dropCardIdx={null}
        creatingTransitNodeId={null}
        onAddHop={fn()}
        onHopChange={fn()}
        onMoveLeft={fn()}
        onMoveRight={fn()}
        onRemoveHop={fn()}
      />
    </DndContext>
  );
}

export const SingboxToSingboxAnytls = meta.story({
  render: () => renderEdge(SB_ENTRY, SB_EXIT_ANYTLS, 'anytls-8445'),
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId('hop-transit-inbound-1')).toHaveTextContent(/anytls-8445/);
    await expect(canvas.getByText(/Routing graph valid/i)).toBeVisible();
  },
});

export const XrayToSingboxAnytlsRejected = meta.story({
  render: () => renderEdge(XRAY_EXIT_XHTTP_ONLY, SB_EXIT_ANYTLS, 'anytls-8445'),
  play: async ({ canvas }) => {
    const alerts = canvas.getAllByRole('alert');
    await expect(alerts.some((el) => /anytls/i.test(el.textContent ?? ''))).toBe(true);
  },
});
