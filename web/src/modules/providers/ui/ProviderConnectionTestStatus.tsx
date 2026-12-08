import { InlineAlertBanner, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ProviderConnectionTestState } from '../model/providerHelpers';

export interface ProviderConnectionTestStatusProps {
  state: ProviderConnectionTestState | null;
}

export function ProviderConnectionTestStatus({ state }: ProviderConnectionTestStatusProps) {
  const { t } = useI18n();
  if (!state) return null;

  if (state.ok) {
    return (
      <div
        role="status"
        data-testid="provider-test-result"
        className="flex flex-col gap-1.5 rounded-md border border-ok/35 bg-ok-tint px-3.5 py-2.5"
      >
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge variant="up" label={t('providers.connectionTestSuccessTitle')} size="sm" />
        </div>
        {state.detail ? (
          <p translate="no" className="type-meta text-fg">
            {state.detail}
          </p>
        ) : null}
      </div>
    );
  }

  return (
    <div data-testid="provider-test-result">
      <InlineAlertBanner
        severity="error"
        title={t('providers.connectionTestFailedTitle')}
        message={state.detail}
      />
    </div>
  );
}
