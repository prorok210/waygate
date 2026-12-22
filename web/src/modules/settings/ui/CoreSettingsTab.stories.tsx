import { http, HttpResponse } from 'msw';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_CORE_SETTINGS } from '@/app/mocks/fixturesOps';
import { handlers } from '@/app/mocks/handlers';
import { CoreSettingsTab } from './CoreSettingsTab';

const CUSTOMIZED_CORE_SETTINGS = {
  ...MOCK_CORE_SETTINGS,
  clash_template: 'mixed-port: 7890\nproxies:\n  # custom override',
};

const meta = preview.meta({
  title: 'Settings/CoreSettingsTab',
  component: CoreSettingsTab,
  parameters: { useMsw: true },
  args: {
    onDirtyChange: fn(),
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings', () => HttpResponse.json(MOCK_CORE_SETTINGS)),
      ...handlers,
    );
  },
});

export const DefaultCollapsed = meta.story({
  play: async ({ canvas }) => {
    const toggle = await canvas.findByTestId('core-expert-override-toggle');
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await expect(canvas.queryByTestId('core-expert-override-customized')).toBeNull();
    await expect(canvas.queryByTestId('core-expert-override-panel')).toBeNull();
  },
});

export const CustomizedCollapsed = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings', () => HttpResponse.json(CUSTOMIZED_CORE_SETTINGS)),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    const toggle = await canvas.findByTestId('core-expert-override-toggle');
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    await expect(canvas.getByTestId('core-expert-override-customized')).toHaveTextContent('Customized');
    await expect(canvas.queryByTestId('core-expert-override-panel')).toBeNull();
  },
});

export const ExpandedTemplates = meta.story({
  play: async ({ canvas, userEvent }) => {
    const toggle = await canvas.findByTestId('core-expert-override-toggle');
    await userEvent.click(toggle);
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await expect(await canvas.findByLabelText(/Clash YAML Template Source/i)).toBeVisible();
    await expect(canvas.getByLabelText(/sing-box JSON Template Source/i)).toBeVisible();
    await expect(canvas.getByLabelText(/Xray JSON Template Source/i)).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/settings', () => HttpResponse.json(CUSTOMIZED_CORE_SETTINGS)),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    const toggle = await canvas.findByTestId('core-expert-override-toggle');
    await expect(toggle).toHaveTextContent(/Расширенное переопределение/);
    await expect(canvas.getByTestId('core-expert-override-customized')).toHaveTextContent('Настроено');
  },
});

export const MobileViewport = meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
});
