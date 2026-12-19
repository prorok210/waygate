import type { ReactNode } from 'react';
import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import type { ChainDraft, GraphAnalysis } from '../model/chainDraft';
import { ChainDragOverlay } from '../ui/ChainDragOverlay';
import { makeNode } from './fixtures';

vi.mock('@dnd-kit/core', () => ({
  DragOverlay: ({ children }: { children?: ReactNode }) => <>{children}</>,
}));

const emptyDraft: ChainDraft = {
  name: 'overlay-test',
  label: '',
  entryPort: 0,
  clientInboundTag: '',
  egressMode: 'direct',
  gatewayId: null,
  enabled: true,
  hops: [],
};

const emptyAnalysis: GraphAnalysis = {
  valid: true,
  hasErrors: false,
  hasWarnings: false,
  issues: [],
  terminatingHopIdx: -1,
  terminatingNode: null,
  hopRoles: [],
  summary: '',
  summaryDescriptor: { kind: 'valid_direct', termIndex: -1 },
};

describe('ChainDragOverlay catalog core labels', () => {
  it.each([
    { coreType: 'singbox' as const, label: 'sing-box', name: 'sb-edge' },
    { coreType: 'haproxy' as const, label: 'HAProxy', name: 'ha-relay' },
    { coreType: 'xray' as const, label: 'Xray', name: 'xr-exit' },
  ])('renders $label label when dragging a $coreType catalog node', ({ coreType, label, name }) => {
    const node = makeNode({ id: 7, name, core_type: coreType });
    renderWithProviders(
      <ChainDragOverlay
        activeDrag={{ source: 'palette', kind: 'node', id: node.id }}
        draft={emptyDraft}
        analysis={emptyAnalysis}
        nodes={[node]}
        gateways={[]}
        canvasScale={1}
      />,
    );

    const overlay = screen.getByTestId('chain-drag-overlay-catalog');
    expect(overlay).toHaveTextContent(name);
    expect(overlay).toHaveTextContent(label);
  });
});
