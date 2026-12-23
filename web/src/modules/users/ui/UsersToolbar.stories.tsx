import { expect, fn, screen } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { UsersToolbar } from './UsersToolbar';

const meta = preview.meta({
  title: 'Users/UsersToolbar',
  component: UsersToolbar,
  args: {
    searchText: '',
    statusFilter: '',
    pageSize: 25,
    onSearchChange: fn(),
    onStatusFilterChange: fn(),
    onPageSizeChange: fn(),
  },
});

export const Default = meta.story({
  play: async ({ canvas, userEvent, args }) => {
    await userEvent.type(canvas.getByRole('textbox', { name: 'Search users' }), 'alice');
    await expect(args.onSearchChange).toHaveBeenCalled();

    await userEvent.click(canvas.getByRole('button', { name: /^Disabled$/ }));
    await expect(args.onStatusFilterChange).toHaveBeenCalledWith('disabled');

    await userEvent.click(canvas.getByRole('combobox', { name: 'Users per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '50 / page' }));
    await expect(args.onPageSizeChange).toHaveBeenCalledWith(50);
  },
});

export const ActiveFilterAndLongQuery = meta.story({
  args: {
    searchText: 'engineering-corporate-user-long-display-name-filter@example.com',
    statusFilter: 'active',
    pageSize: 100,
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
    await expect(canvasElement.textContent).toContain('Активные');
  },
});
