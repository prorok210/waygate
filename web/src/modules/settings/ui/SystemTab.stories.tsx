import { delay, http, HttpResponse } from 'msw';
import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_SYSTEM_DATABASE } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { AuthProvider } from '@/modules/auth';
import { SystemTab } from './SystemTab';

const meta = preview.meta({
  title: 'Settings/SystemTab',
  component: SystemTab,
  parameters: { useMsw: true },
  decorators: [
    (Story) => (
      <AuthProvider skipInitialBoot>
        <Story />
      </AuthProvider>
    ),
  ],
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () => HttpResponse.json(MOCK_SYSTEM_DATABASE)),
      ...handlers,
    );
  },
});

export const Healthy = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
    await expect(canvas.getByText(/pg_dump/i)).toBeVisible();
  },
});

export const Degraded = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({
          engine: 'postgresql',
          status: 'degraded',
          server_version: '',
          schema_version: 0,
          pool: {
            acquired_conns: 0,
            idle_conns: 0,
            total_conns: 0,
            max_conns: 25,
          },
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Degraded')).toBeVisible();
    await expect(canvas.getByText(/reported a degraded state/i)).toBeVisible();
    await expect(canvas.getByText('0 / 25')).toBeVisible();
  },
});

export const RequestError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({ code: 'internal_error', error: 'database status check failed' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(/database status check failed/i)).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Retry' })).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: /База данных PostgreSQL/i })).toBeVisible();
    await expect(await canvas.findByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
  },
});

export const Loading = meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', async () => {
        await delay('infinite');
        return HttpResponse.json(MOCK_SYSTEM_DATABASE);
      }),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'PostgreSQL Database' })).toBeVisible();
    await expect(canvas.queryByText('17.4')).not.toBeInTheDocument();
  },
});

export const MobileViewport = meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
  },
});
