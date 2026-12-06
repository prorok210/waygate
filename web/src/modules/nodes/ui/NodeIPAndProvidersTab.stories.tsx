import { HttpResponse, http } from 'msw';
import { expect, waitFor, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { MOCK_CLOUD_SERVERS } from '@/app/mocks/fixturesProviders';
import { handlers } from '@/app/mocks/handlers';
import { NodeIPAndProvidersTab } from './NodeIPAndProvidersTab';

const syncedDetail = buildMockNodeDetail(1)!;
const unboundDetail = buildMockNodeDetail(4)!;

async function waitForButtonsSettled(canvasElement: HTMLElement) {
  await waitFor(() => {
    const busyButtons = canvasElement.querySelectorAll('button[disabled][aria-busy="true"]');
    expect(busyButtons.length).toBe(0);
  });
  await new Promise((resolve) => setTimeout(resolve, 200));
}

const meta = preview.meta({
  title: 'Nodes/NodeIPAndProvidersTab',
  component: NodeIPAndProvidersTab,
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    detail: syncedDetail,
  },
});

export const RunningWithDiscovery = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByTestId('node-cloud-status-card');
    await waitForButtonsSettled(canvasElement);
  },
});

export const DriftedOffVM = meta.story({
  beforeEach({ msw }) {
    const offSrv = MOCK_CLOUD_SERVERS[1]![2]!;
    msw.use(
      http.get('/api/v1/nodes/:id/provider-info', () =>
        HttpResponse.json({
          node_id: 1,
          supported: true,
          provider_id: 1,
          provider_name: 'hetzner-de',
          provider_kind: 'hetzner',
          server_id: offSrv.id,
          server: offSrv,
          ipv4_drift: true,
          ipv6_drift: true,
          node_public_ipv4: syncedDetail.node.public_ipv4,
          node_public_ipv6: syncedDetail.node.public_ipv6,
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByText(/Node public IP differs from provider VM/i);
    await waitForButtonsSettled(canvasElement);
  },
});

export const UnboundNode = meta.story({
  args: {
    detail: unboundDetail,
  },
  play: async ({ canvasElement }) => {
    await waitForButtonsSettled(canvasElement);
  },
});
