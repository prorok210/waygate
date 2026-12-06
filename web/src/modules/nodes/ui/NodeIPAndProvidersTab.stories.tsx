import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { NodeIPAndProvidersTab } from './NodeIPAndProvidersTab';

const detail1 = buildMockNodeDetail(1)!;
const detail3 = buildMockNodeDetail(3)!;

const meta = preview.meta({
  title: 'Nodes/NodeIPAndProvidersTab',
  component: NodeIPAndProvidersTab,
  parameters: { layout: 'padded' },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  args: {
    detail: detail1,
  },
});

export const DefaultBoundNode = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Change IP' })).toBeEnabled();
    await expect(canvas.getByRole('button', { name: 'Run IP Check' })).toBeEnabled();
  },
});

export const ActiveRotationAndFailingProbe = meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Change IP' })).toBeDisabled();
  },
});

export const UnboundManualNode = meta.story({
  args: {
    detail: {
      ...detail1,
      node: { ...detail1.node, ip_provider_id: null, dns_provider_id: null },
      ip_provider: null,
      dns_provider: null,
    },
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
