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
        data-testid="provider-test-result"
        role="status"
        className="flex flex-col gap-1.5 rounded-md border border-ok/35 bg-ok-tint/35 px-3.5 py-2.5"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge variant="up" label={t('providers.connectionTestSuccessTitle')} size="sm" />
            <span translate="no" className="type-mono-sm text-fg">
              {t('providers.connectionLatencyMs', { ms: state.latencyMs })}
            </span>
          </div>
          {state.accountHint ? (
            <span translate="no" className="type-mono-sm text-fg-secondary">
              {state.accountHint}
            </span>
          ) : null}
        </div>
        {state.detail ? <span className="type-meta text-fg-secondary">{state.detail}</span> : null}
      </div>
    );
  }

  const title =
    state.latencyMs !== undefined
      ? `${t('providers.connectionTestFailedTitle')} · ${t('providers.connectionLatencyMs', { ms: state.latencyMs })}`
      : t('providers.connectionTestFailedTitle');

  return (
    <div data-testid="provider-test-result">
      <InlineAlertBanner
        severity="error"
        title={title}
        message={state.detail || t('providers.connectionTestFailedTitle')}
      />
    </div>
  );
}
