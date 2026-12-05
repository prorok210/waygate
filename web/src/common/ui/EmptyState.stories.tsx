import { expect, fn } from 'storybook/test';
import preview from '../../../.storybook/preview';
import { EmptyState, NavNodes, Plus } from './index';

const meta = preview.meta({
  title: 'UI/EmptyState',
  component: EmptyState,
  args: {
    icon: <NavNodes size={20} />,
    title: 'No cluster nodes registered',
    description: 'Register your first edge or exit node over the WireGuard overlay to start routing.',
    primaryAction: {
      label: 'Add Node',
      leftIcon: <Plus size={14} />,
      onClick: fn(),
    },
    secondaryAction: {
      label: 'Read Setup Guide',
      onClick: fn(),
    },
  },
});

export const Default = meta.story({
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole('heading', { level: 3, name: 'No cluster nodes registered' }),
    ).toBeVisible();
  },
});

export const HeadingLevelH2 = meta.story({
  args: {
    headingLevel: 'h2',
  },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole('heading', { level: 2, name: 'No cluster nodes registered' }),
    ).toBeVisible();
  },
});
