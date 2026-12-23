import { HttpResponse, http } from 'msw';
import { expect, screen, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { RoutingProfilesTab } from './RoutingProfilesTab';

const meta = preview.meta({
  title: 'Modules/RoutingProfiles/RoutingProfilesTab',
  component: RoutingProfilesTab,
  parameters: {
    useMsw: true,
  },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Default = meta.story({});

export const Empty = meta.story({
  beforeEach({ msw }) {
    msw.use(http.get('*/api/v1/routing-profiles', () => HttpResponse.json({ items: [] })));
  },
});

export const LoadError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('*/api/v1/routing-profiles', () =>
        HttpResponse.json({ code: 'internal_error', error: 'boom' }, { status: 500 }),
      ),
    );
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});

export const LightTheme = meta.story({
  globals: { theme: 'light' },
});

export const MobileViewport = meta.story({
  globals: { viewport: { value: 'mobile1' } },
});

export const DrawerComboboxAndDirtyGuard = meta.story({
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByRole('button', { name: /New Profile/i }));
    const dialog = await screen.findByRole('dialog', { name: /Create Routing Profile/i });
    await userEvent.type(within(dialog).getByLabelText(/Profile Name/i), 'split-story');
    await userEvent.click(within(dialog).getByLabelText('Action'));
    await userEvent.click(await screen.findByRole('option', { name: 'Gateway' }));
    const gwCombo = within(dialog).getByRole('combobox', { name: /Gateway/i });
    await userEvent.click(gwCombo);
    await userEvent.click(await screen.findByRole('option', { name: /gw-egress-01/i }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await expect(await within(dialog).findByRole('alert')).toHaveTextContent(/unsaved changes/i);
  },
});
