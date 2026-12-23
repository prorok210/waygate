import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { AuthProvider } from '@/modules/auth';
import { TotpSecurityCard } from './TotpSecurityCard';

const meta = preview.meta({
  title: 'Account/TotpSecurityCard',
  component: TotpSecurityCard,
  parameters: { useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const EnabledHealthy = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialRecoveryCodesRemaining={8}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(canvas.getByText('8 remaining')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Regenerate Codes' })).toBeVisible();
  },
});

export const LowRecoveryCodes = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialRecoveryCodesRemaining={2}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(canvas.getByText('2 remaining')).toBeVisible();
    await expect(canvas.getByText(/Only 2 recovery code/i)).toBeVisible();
  },
});

export const EmptyRecoveryCodes = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialRecoveryCodesRemaining={0}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(canvas.getByText('0 remaining')).toBeVisible();
    await expect(canvas.getByText(/No recovery codes remain/i)).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialRecoveryCodesRemaining={2}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Осталось: 2')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Перевыпустить коды' })).toBeVisible();
  },
});
