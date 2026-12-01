import type { IPRotationDTO } from '@/api/types';
import { Chevron } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface RotationDiffSectionProps {
  rotation: IPRotationDTO;
  jsonExpanded: boolean;
  onToggleJson: () => void;
}

export function RotationDiffSection({ rotation, jsonExpanded, onToggleJson }: RotationDiffSectionProps) {
  const { t } = useI18n();

  return (
    <>
      {/* IP Diff Well */}
      <div
        className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-input p-3.5"
        style={rotation.state === 'verifying' ? { backgroundImage: 'var(--hatch-pattern-teal)' } : undefined}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="type-header text-fg-secondary">{t('ip.stepper.diffHeading')}</span>
          {rotation.state === 'verifying' ? (
            <span className="type-mono-sm text-series-teal">{t('ip.stepper.diffVerifying')}</span>
          ) : null}
        </div>

        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <div className="flex items-center justify-between gap-2 rounded-sm border border-line-divider bg-surface/90 px-3 py-2">
            <span className="type-meta text-fg-muted">IPv4</span>
            <span translate="no" className="type-mono-sm num text-fg">
              {rotation.old_ipv4 || '—'} <span className="text-line-control">→</span>{' '}
              <span className={rotation.new_ipv4 ? 'text-series-teal' : 'text-fg-muted'}>
                {rotation.new_ipv4 || '—'}
              </span>
            </span>
          </div>
          <div className="flex items-center justify-between gap-2 rounded-sm border border-line-divider bg-surface/90 px-3 py-2">
            <span className="type-meta text-fg-muted">IPv6</span>
            <span translate="no" className="type-mono-sm num text-fg">
              {rotation.old_ipv6 || '—'} <span className="text-line-control">→</span>{' '}
              <span className={rotation.new_ipv6 ? 'text-series-teal' : 'text-fg-muted'}>
                {rotation.new_ipv6 || '—'}
              </span>
            </span>
          </div>
        </div>
      </div>

      {/* Collapsible Plan & Rollback JSON Snapshot */}
      <div>
        <button
          type="button"
          aria-expanded={jsonExpanded}
          onClick={onToggleJson}
          className="waygate-touch-target inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-fg-secondary hover:text-fg"
        >
          <Chevron size={14} direction={jsonExpanded ? 'down' : 'right'} />
          <span>{jsonExpanded ? t('ip.stepper.inspectJsonHide') : t('ip.stepper.inspectJsonShow')}</span>
        </button>

        {jsonExpanded ? (
          <div className="mt-2 grid grid-cols-1 gap-3 lg:grid-cols-2">
            <div className="flex flex-col gap-1">
              <span className="type-header text-fg-secondary">{t('ip.stepper.planSnapshot')}</span>
              <pre
                translate="no"
                className="type-mono max-h-60 overflow-auto rounded-md border border-line-hairline bg-input p-3 text-fg-code"
              >
                <code>{JSON.stringify(rotation.plan ?? {}, null, 2)}</code>
              </pre>
            </div>
            <div className="flex flex-col gap-1">
              <span className="type-header text-fg-secondary">{t('ip.stepper.rollbackSnapshot')}</span>
              <pre
                translate="no"
                className="type-mono max-h-60 overflow-auto rounded-md border border-line-hairline bg-input p-3 text-warn"
              >
                <code>{JSON.stringify(rotation.rollback ?? {}, null, 2)}</code>
              </pre>
            </div>
          </div>
        ) : null}
      </div>
    </>
  );
}
