import { expect, fn, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { SubscriptionsToolbar } from './SubscriptionsToolbar';

const meta = preview.meta({
  title: 'Subscriptions/SubscriptionsToolbar',
  component: SubscriptionsToolbar,
  args: {
    searchText: '',
    selectedUserId: undefined,
    userFilterOptions: [
      { value: '', label: 'All users' },
      { value: '1', label: 'alice' },
      { value: '2', label: 'boris' },
    ],
    validStatus: '',
    pageSize: 25,
    onSearchChange: fn(),
    onUserFilterChange: fn(),
    onStatusFilterChange: fn(),
    onPageSizeChange: fn(),
  },
});

export const Default = meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search subscriptions' }), 'phone');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Limited$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('limited');

    await userEvent.click(canvas.getByRole('combobox', { name: 'Subscriptions per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '100 / page' }));
    await expect(args.onPageSizeChange).toHaveBeenCalledWith(100);
  },
});

export const LongUserAndQuery = meta.story({
  args: {
    searchText: 'long-device-subscription-profile-name-for-overflow-check',
    selectedUserId: 1,
    userFilterOptions: [
      { value: '', label: 'All users' },
      { value: '1', label: 'engineering-corporate-account-owner' },
    ],
    validStatus: 'expired',
    pageSize: 50,
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('25 / стр.');
    await expect(canvasElement.textContent).toContain('Истекла');
  },
});
