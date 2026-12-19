import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import type { IPRotationDTO } from '@/api/types';
import { RotationStepper } from './RotationStepper';

const BASE_ROTATION: IPRotationDTO = {
  id: 801,
  node_id: 3,
  node_name: 'exit-us-03',
  provider_id: 1,
  state: 'planned',
  old_ipv4: '203.0.113.77',
  new_ipv4: '203.0.113.88',
  old_ipv6: '2001:db8::77',
  new_ipv6: '2001:db8::88',
  error: '',
  plan: { allocate_ipv4: false, domain: 'exit-us-03.example.com' },
  rollback: null,
  created_at: '2026-12-02T14:35:00Z',
  updated_at: '2026-12-02T14:56:00Z',
};

const meta = preview.meta({
  title: 'IP/RotationStepper',
  component: RotationStepper,
  parameters: { useMsw: true },
  args: {
    rotation: BASE_ROTATION,
    showNodeLink: false,
    onMutated: fn(),
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Planned = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: 'Run Pre-Cutover Gate' })).toBeVisible();
  },
});

export const Verifying = meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'verifying',
      rollback: { prior_ipv4: '203.0.113.77' },
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Rollback Rotation' })).toBeEnabled();
  },
});

export const FailedWithRollback = meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'failed',
      error: 'New IP TCP probe failed after cutover',
      rollback: { prior_ipv4: '203.0.113.77' },
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('New IP TCP probe failed after cutover')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Rollback Rotation' })).toBeEnabled();
  },
});

export const Completed = meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'completed',
    },
  },
});
