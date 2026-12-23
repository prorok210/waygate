import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { formatHostPort } from '@/common/format';
import { blockNonDigitKeyDown } from '@/common/numericInput';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainDraft } from '../model/chainDraft';
import { getNodeClientInbounds, resolveNodeClientInbound } from '../model/clientInboundValidation';

export interface ChainMetadataFormProps {
  draft: ChainDraft;
  entryPortInput: string;
  defaultEntryPort?: number;
  gateways: Schemas['GatewayDTO'][];
  terminatingNode?: Schemas['NodeDTO'] | null;
  terminatingHopIdx?: number;
  nameError?: string;
  labelError?: string;
  portError?: string;
  inboundError?: string;
  gatewayError?: string;
  onNameBlur: () => void;
  onNameChange: (next: string) => void;
  onLabelChange: (next: string) => void;
  onEntryPortChange: (raw: string) => void;
  onClientInboundTagChange?: (nextTag: string) => void;
  onEnabledChange: (enabled: boolean) => void;
  onEgressModeChange: (mode: Schemas['ChainEgressMode']) => void;
  onGatewayChange: (gatewayId: number | null) => void;
  canMutate?: boolean;
}

export function ChainMetadataForm({
  draft,
  entryPortInput,
  defaultEntryPort = 443,
  gateways,
  terminatingNode = null,
  terminatingHopIdx = 0,
  nameError,
  labelError,
  portError,
  inboundError,
  gatewayError,
  onNameBlur,
  onNameChange,
  onLabelChange,
  onEntryPortChange,
  onClientInboundTagChange,
  onEnabledChange,
  onEgressModeChange,
  onGatewayChange,
  canMutate = true,
}: ChainMetadataFormProps) {
  const { t } = useI18n();

  const nodeInbounds = getNodeClientInbounds(terminatingNode);
  const primaryInbound = nodeInbounds.find((ib) => ib.is_default || ib.tag === '') ?? nodeInbounds[0] ?? null;
  const namedInbounds = nodeInbounds.filter((ib) => !ib.is_default && ib.tag !== '');
  const selectedTag = draft.clientInboundTag.trim();
  const selectedInbound = resolveNodeClientInbound(terminatingNode, selectedTag);
  const showInboundControl =
    draft.egressMode !== 'blackhole' && terminatingNode !== null && nodeInbounds.length > 0;
  const showInboundSelect = showInboundControl && (namedInbounds.length > 0 || selectedTag !== '');
  const isDirectNamedInbound = selectedTag !== '' && terminatingHopIdx === 0;
  const isHaproxyNamedInbound = selectedTag !== '' && terminatingHopIdx > 0;

  const entryPortHelper = isDirectNamedInbound
    ? t('chains.fieldEntryPortControlledByInbound', {
        port: selectedInbound?.listen_port ?? 443,
      })
    : isHaproxyNamedInbound && selectedInbound
      ? t('chains.fieldEntryPortHaproxyHelper', { port: selectedInbound.listen_port })
      : t('chains.fieldEntryPortHelper');

  return (
    <section
      aria-label={t('chains.metadataSectionTitle')}
      className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-4"
    >
      <div className="grid grid-cols-1 items-start gap-4 md:grid-cols-2 xl:grid-cols-4">
        <FormField id="chain-name-input" label={t('chains.fieldChainName')} required error={nameError}>
          <TextInput
            id="chain-name-input"
            monospace
            disabled={!canMutate}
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
            disabled={!canMutate}
            hasError={Boolean(labelError)}
            value={draft.label}
            placeholder={t('chains.fieldDisplayLabelPlaceholder')}
            onChange={(e) => onLabelChange(e.target.value)}
          />
        </FormField>

        <FormField
          id="chain-entry-port-input"
          label={t('chains.fieldEntryPort')}
          helperText={entryPortHelper}
          error={portError}
        >
          <TextInput
            id="chain-entry-port-input"
            type="text"
            inputMode="numeric"
            pattern="[0-9]*"
            maxLength={5}
            monospace
            disabled={!canMutate || isDirectNamedInbound}
            hasError={Boolean(portError)}
            placeholder={String(defaultEntryPort)}
            value={
              isDirectNamedInbound ? String(selectedInbound?.listen_port ?? defaultEntryPort) : entryPortInput
            }
            onKeyDown={blockNonDigitKeyDown}
            onChange={(e) => onEntryPortChange(e.target.value)}
          />
        </FormField>

        <div className="flex flex-col gap-1.5">
          <span className="type-table min-h-[1.25rem] leading-tight text-fg">
            {t('chains.fieldEnabledLabel')}
          </span>
          <button
            type="button"
            role="switch"
            aria-checked={draft.enabled}
            disabled={!canMutate}
            data-testid="chain-enabled-switch"
            onClick={() => onEnabledChange(!draft.enabled)}
            className={cn(
              'waygate-touch-target inline-flex h-11 items-center justify-between gap-3 rounded-md border px-3 text-left transition-[border-color,background-color] duration-150 disabled:cursor-not-allowed disabled:opacity-60 md:h-10',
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

      <div
        className={cn(
          'grid grid-cols-1 gap-4',
          draft.egressMode === 'gateway' && showInboundControl ? 'md:grid-cols-3' : 'md:grid-cols-2',
        )}
      >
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
                  disabled={!canMutate}
                  onClick={() => onEgressModeChange(mode)}
                  className={cn(
                    'waygate-touch-target h-8 rounded-sm border px-2.5 text-[0.8125rem] font-medium transition-[background-color,color,border-color] duration-150 ease-out disabled:cursor-not-allowed disabled:opacity-60',
                    active
                      ? 'border-accent-signal/55 bg-accent-tint/60 text-fg'
                      : 'border-transparent bg-transparent text-fg-secondary hover:bg-elevated/60 hover:text-fg',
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
              disabled={!canMutate}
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

        {showInboundSelect ? (
          <FormField
            id="chain-client-inbound-select"
            label={t('chains.fieldClientInbound')}
            error={inboundError}
          >
            <Select
              id="chain-client-inbound-select"
              data-testid="chain-client-inbound-select"
              disabled={!canMutate}
              hasError={Boolean(inboundError)}
              value={selectedTag}
              onValueChange={(val) => onClientInboundTagChange?.(val)}
            >
              <option value="">
                {t('chains.clientInboundDefaultOption', {
                  transport: primaryInbound?.transport ?? 'xhttp',
                  port: primaryInbound?.listen_port ?? 443,
                })}
              </option>
              {namedInbounds.map((ib) => {
                const base = ib.label ? `${ib.label} (${ib.tag})` : ib.tag;
                const suffix = !ib.enabled ? ` · ${t('chains.clientInboundDisabledSuffix')}` : '';
                return (
                  <option key={ib.tag} value={ib.tag} disabled={!ib.enabled}>
                    {`${base} · ${ib.transport} · ${ib.security_mode} · :${ib.listen_port}${suffix}`}
                  </option>
                );
              })}
              {selectedTag && !selectedInbound ? (
                <option value={selectedTag} disabled>
                  {`${selectedTag} (${t('chains.clientInboundMissingSuffix')})`}
                </option>
              ) : null}
            </Select>
          </FormField>
        ) : showInboundControl && terminatingNode && primaryInbound ? (
          <div className="flex flex-col gap-1.5" data-testid="chain-client-inbound-default-hint">
            <span className="type-table text-fg">{t('chains.fieldClientInbound')}</span>
            <div className="flex h-10 flex-wrap items-center justify-between gap-2 rounded-md border border-line-hairline bg-input/60 px-3">
              <span className="type-mono-sm text-fg-secondary">
                {t('chains.clientInboundDefaultShort', {
                  transport: primaryInbound.transport,
                  port: primaryInbound.listen_port,
                })}
              </span>
              {canMutate ? (
                <Link
                  to="/nodes/$id/core/edit"
                  params={{ id: String(terminatingNode.id) }}
                  className="type-meta font-medium text-accent-signal hover:underline"
                >
                  {t('chains.clientInboundAddOnNodeLink')}
                </Link>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>
    </section>
  );
}
