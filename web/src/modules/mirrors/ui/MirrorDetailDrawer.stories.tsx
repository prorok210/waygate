import { expect, fn, screen, waitFor } from 'storybook/test';
import { MOCK_MIRRORS } from '@/app/mocks/fixturesMirrors';
import preview from '../../../../.storybook/preview';
import { MirrorDetailDrawer } from './MirrorDetailDrawer';

const meta = preview.meta({
  title: 'Mirrors/MirrorDetailDrawer',
  component: MirrorDetailDrawer,
  args: {
    mirror: MOCK_MIRRORS[0]!,
    canMutate: true,
    onClose: fn(),
    onCheck: fn(),
    onRenew: fn(),
    onToggleEnabled: fn(),
    onEdit: fn(),
  },
});

export const ActiveMirror = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
});

export const DegradedAcme = meta.story({
  args: {
    mirror: MOCK_MIRRORS[1]!,
  },
});

export const ViewerReadOnly = meta.story({
  args: { canMutate: false },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});
