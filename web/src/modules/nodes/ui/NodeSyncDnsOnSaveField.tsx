import { useI18n } from '@/i18n';

export interface NodeSyncDnsOnSaveFieldProps {
  idPrefix: string;
  checked: boolean;
  disabled?: boolean;
  disabledReason?: string;
  onChange: (checked: boolean) => void;
}

export function NodeSyncDnsOnSaveField({
  idPrefix,
  checked,
  disabled = false,
  disabledReason,
  onChange,
}: NodeSyncDnsOnSaveFieldProps) {
  const { t } = useI18n();
  const isDisabled = disabled || Boolean(disabledReason);
  const inputId = `${idPrefix}-sync-dns-on-save`;

  return (
    <div className="border-t border-line-divider px-3.5 py-2.5">
      <label
        htmlFor={inputId}
        className={`flex items-start gap-2.5 text-fg ${isDisabled ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'}`}
      >
        <input
          id={inputId}
          type="checkbox"
          checked={checked && !disabledReason}
          disabled={isDisabled}
          onChange={(e) => onChange(e.target.checked)}
          className="mt-0.5 size-4 accent-accent"
          data-testid={inputId}
        />
        <span className="flex flex-col gap-0.5">
          <span className="type-table">{t('nodes.dnsSync.syncOnSaveLabel')}</span>
          <span className="type-meta text-fg-secondary">
            {disabledReason || t('nodes.dnsSync.syncOnSaveHelper')}
          </span>
        </span>
      </label>
    </div>
  );
}
