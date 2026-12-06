import { expect, fn, screen, within } from 'storybook/test';
import { handlers, resetMockState } from '@/app/mocks/handlers';
import preview from '../../../../.storybook/preview';
import { AddProviderDrawer } from './AddProviderDrawer';

const meta = preview.meta({
  title: 'Providers/AddProviderDrawer',
  component: AddProviderDrawer,
  args: {
    open: true,
    onOpenChange: fn(),
  },
  beforeEach({ msw }) {
    resetMockState();
    msw.use(...handlers);
  },
});

export const DefaultHetzner = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(await within(dialog).findByLabelText(/API Token/i)).toBeVisible();
    await expect(within(dialog).queryByLabelText(/API Base URL/i)).not.toBeInTheDocument();
  },
});

export const SprintboxExpandedAdvanced = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByLabelText(/API Token/i);
    await userEvent.click(within(dialog).getByLabelText(/Provider Type/i));
    await userEvent.click(await screen.findByRole('option', { name: /Sprintbox \(sprintbox\)/i }));
    const toggle = await within(dialog).findByRole('button', { name: /Advanced options/i });
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(toggle);
    await expect(within(dialog).getByLabelText(/Auth Scheme/i)).toBeVisible();
  },
});

export const CloudflareDnsWithConnectionTest = meta.story({
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await within(dialog).findByLabelText(/API Token/i);
    await userEvent.click(within(dialog).getByLabelText(/Category/i));
    await userEvent.click(await screen.findByRole('option', { name: /DNS Providers/i }));
    const zoneInput = await within(dialog).findByLabelText(/Default Zone ID/i);
    await userEvent.type(within(dialog).getByLabelText(/API Token/i), 'example-cf-token');
    await userEvent.type(zoneInput, 'zone-example-001');
    await userEvent.click(within(dialog).getByRole('button', { name: /Test Connection/i }));
    const banner = await within(dialog).findByTestId('provider-test-result');
    await expect(within(banner).getByText('Connection verified')).toBeVisible();
    await expect(within(banner).getByText('example.com (zone-example-001)')).toBeVisible();
  },
});
