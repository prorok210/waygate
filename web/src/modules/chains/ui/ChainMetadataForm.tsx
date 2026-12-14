import type { ChainEgressMode, GatewayDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatHostPort } from '@/common/format';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainDraft } from '../model/chainDraft';

export interface ChainMetadataFormProps {
  draft: ChainDraft;
  entryPortInput: string;
  gateways: GatewayDTO[];
  nameError?: string;
  labelError?: string;
  portError?: string;
  gatewayError?: string;
  onNameBlur: () => void;
  onNameChange: (next: string) => void;
  onLabelChange: (next: string) => void;
  onEntryPortChange: (raw: string) => void;
  onEnabledChange: (enabled: boolean) => void;
  onEgressModeChange: (mode: ChainEgressMode) => void;
  onGatewayChange: (gatewayId: number | null) => void;
}

export function ChainMetadataForm({
  draft,
  entryPortInput,
  gateways,
  nameError,
  labelError,
  portError,
  gatewayError,
  onNameBlur,
  onNameChange,
  onLabelChange,
  onEntryPortChange,
  onEnabledChange,
  onEgressModeChange,
  onGatewayChange,
}: ChainMetadataFormProps) {
  const { t } = useI18n();

  return (
    <section
      aria-label={t('chains.metadataSectionTitle')}
      className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4"
    >
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <FormField id="chain-name-input" label={t('chains.fieldChainName')} required error={nameError}>
          <TextInput
            id="chain-name-input"
            monospace
            hasError={Boolean(nameError)}
            value={draft.name}
            placeholder={t('chains.fieldChainNamePlaceholder')}
            onBlur={onNameBlur}
            onChange={(e) => onNameChange(e.target.value)}
          />
        </FormField>

        <FormField
          id="chain-label-input"
          label={t('chains.fieldDisplayLabel')}
          optional
          optionalLabel={t('common.optional')}
          error={labelError}
        >
          <TextInput
            id="chain-label-input"
            hasError={Boolean(labelError)}
            value={draft.label}
            placeholder={t('chains.fieldDisplayLabelPlaceholder')}
            onChange={(e) => onLabelChange(e.target.value)}
          />
        </FormField>

        <FormField
          id="chain-entry-port-input"
          label={t('chains.fieldEntryPort')}
          helperText={t('chains.fieldEntryPortHelper')}
          error={portError}
        >
          <TextInput
            id="chain-entry-port-input"
            type="text"
            inputMode="numeric"
            monospace
            hasError={Boolean(portError)}
            value={entryPortInput}
            onChange={(e) => onEntryPortChange(e.target.value)}
          />
        </FormField>

        <div className="flex flex-col gap-1.5">
          <span className="type-table text-fg">{t('chains.fieldEnabledLabel')}</span>
          <button
            type="button"
            role="switch"
            aria-checked={draft.enabled}
            data-testid="chain-enabled-switch"
            onClick={() => onEnabledChange(!draft.enabled)}
            className={cn(
              'waygate-touch-target inline-flex h-11 items-center justify-between gap-3 rounded-md border px-3 text-left transition-[border-color,background-color] duration-150 md:h-10',
              draft.enabled
                ? 'border-ok/40 bg-ok-tint/50 text-fg'
                : 'border-line-control bg-input text-fg-secondary',
            )}
          >
            <span className="type-table font-medium">
              {draft.enabled ? t('common.enabled') : t('common.disabled')}
            </span>
            <span
              aria-hidden="true"
              className={cn(
                'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors duration-150',
                draft.enabled ? 'border-ok/50 bg-ok/30' : 'border-line-rim bg-elevated',
              )}
            >
              <span
                className={cn(
                  'inline-block size-3.5 rounded-full transition-transform duration-150',
                  draft.enabled ? 'translate-x-4 bg-ok' : 'translate-x-0.5 bg-fg-muted',
                )}
              />
            </span>
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <span className="type-table text-fg">
            {t('chains.fieldEgressMode')}
            <span className="ml-1 text-crit" aria-hidden="true">
              *
            </span>
          </span>
          <div
            role="group"
            aria-label={t('chains.fieldEgressMode')}
            className="grid grid-cols-3 gap-1 rounded-md border border-line-control bg-input p-1"
          >
            {(['direct', 'gateway', 'blackhole'] as const).map((mode) => {
              const active = draft.egressMode === mode;
              const label =
                mode === 'direct'
                  ? t('chains.egressDirect')
                  : mode === 'gateway'
                    ? t('chains.egressGateway')
                    : t('chains.egressBlackhole');
              return (
                <button
                  key={mode}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onEgressModeChange(mode)}
                  className={cn(
                    'waygate-touch-target h-8 rounded-sm border px-2.5 text-[0.8125rem] font-medium transition-[background-color,color,border-color] duration-150 ease-out',
                    active
                      ? 'waygate-pill-active border-accent-signal/45 text-fg'
                      : 'border-transparent text-fg-secondary hover:text-fg',
                  )}
                >
                  {label}
                </button>
              );
            })}
          </div>
        </div>

        {draft.egressMode === 'gateway' ? (
          <FormField
            id="chain-egress-gateway-select"
            label={t('chains.fieldEgressGateway')}
            required
            error={gatewayError}
          >
            <Select
              id="chain-egress-gateway-select"
              hasError={Boolean(gatewayError)}
              value={draft.gatewayId !== null ? String(draft.gatewayId) : ''}
              onValueChange={(rawVal) => {
                const trimmed = rawVal.trim();
                onGatewayChange(/^\d+$/.test(trimmed) ? Number(trimmed) : null);
              }}
            >
              <option value="">{t('chains.selectEgressGatewayPlaceholder')}</option>
              {gateways.map((gw) => (
                <option key={gw.id} value={String(gw.id)}>
                  {gw.name} ({gw.protocol} ·{' '}
                  {formatHostPort(gw.summary?.host, gw.summary?.port ?? 443) || '—'})
                </option>
              ))}
            </Select>
          </FormField>
        ) : null}
      </div>
    </section>
  );
}
