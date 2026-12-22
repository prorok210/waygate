import { expect, fn, screen, waitFor, within } from 'storybook/test';
import { MOCK_CHAINS, MOCK_NODES, MOCK_SUBSCRIPTIONS } from '@/app/mocks/fixtures';
import { handlers, resetMockState } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { SubscriptionDeliveryDrawer } from './SubscriptionDeliveryDrawer';

const SAMPLE_SUB = MOCK_SUBSCRIPTIONS[0]!;

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionDeliveryDrawer',
  component: SubscriptionDeliveryDrawer,
  parameters: { useMsw: true },
  args: {
    open: true,
    onOpenChange: fn(),
    subscriptionId: SAMPLE_SUB.id,
    initialSubscription: SAMPLE_SUB,
    chains: MOCK_CHAINS,
    nodes: MOCK_NODES,
    onEditSubscription: fn(),
  },
  beforeEach({ msw }) {
    resetMockState();
    msw.use(...handlers);
  },
});

export const RotateTokenTwoModeDialog = meta.story({
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Rotate Token/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Revoke & reissue credentials \+ subscription link/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Rotate subscription link only/i,
      }),
    ).not.toBeChecked();
    await waitFor(async () => {
      await expect(within(alertDialog).getByRole('button', { name: 'Revoke & Reissue' })).toBeVisible();
    });
  },
});

export const RotateTokenTwoModeDialogRussian = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Обновить токен/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Отозвать и перевыпустить учётные данные \+ ссылку/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Обновить только ссылку подписки/i,
      }),
    ).not.toBeChecked();
    await waitFor(async () => {
      await expect(
        within(alertDialog).getByRole('button', { name: 'Отозвать и перевыпустить' }),
      ).toBeVisible();
    });
  },
});
