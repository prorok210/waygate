import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { UsersToolbar } from './UsersToolbar';

const meta = preview.meta({
  title: 'Users/UsersToolbar',
  component: UsersToolbar,
  args: {
    searchText: '',
    statusFilter: '',
    onSearchChange: fn(),
    onStatusFilterChange: fn(),
  },
});

export const Default = meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search users' }), 'alice');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Disabled$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('disabled');
  },
});

export const ActiveFilterAndLongQuery = meta.story({
  args: {
    searchText: 'engineering-corporate-user-long-display-name-filter@example.com',
    statusFilter: 'active',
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
    await expect(canvasElement.textContent).toContain('Активные');
  },
});
