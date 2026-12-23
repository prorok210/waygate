import type { Schemas } from '@/api/types';
import { Button, Plus, Select } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface CanvasHopTransitInboundSelectProps {
  index: number;
  value: string;
  fallbackValue?: string;
  transitInbounds: readonly Schemas['TransitInboundDescriptor'][];
  resolvedInbound?: Schemas['TransitInboundDescriptor'] | null;
  isAutoFallback?: boolean;
  prevCoreType?: string;
  showFallbackSelect?: boolean;
  effectivePrimaryTag?: string;
  showCreateCompatibleAction?: boolean;
  creatingCompatible?: boolean;
  onChange: (nextTag: string) => void;
  onFallbackChange?: (nextTag: string) => void;
  onCreateCompatible?: () => void;
  canMutate?: boolean;
}

export function CanvasHopTransitInboundSelect({
  index,
  value,
  fallbackValue = '',
  transitInbounds,
  resolvedInbound = null,
  isAutoFallback = false,
  prevCoreType,
  showFallbackSelect = false,
  effectivePrimaryTag = '',
  showCreateCompatibleAction = false,
  creatingCompatible = false,
  onChange,
  onFallbackChange,
  onCreateCompatible,
  canMutate = true,
}: CanvasHopTransitInboundSelectProps) {
  const { t } = useI18n();
  const trimmed = value.trim();
  const missingTag = trimmed !== '' && !transitInbounds.some((item) => item.tag === trimmed);
  const trimmedFallback = fallbackValue.trim();
  const missingFallbackTag =
    trimmedFallback !== '' && !transitInbounds.some((item) => item.tag === trimmedFallback);
  const showAutoResolvedHint =
    trimmed === '' && isAutoFallback && resolvedInbound !== null && !resolvedInbound.is_default;

  return (
    <div className="flex flex-col gap-1" onClick={(e) => e.stopPropagation()}>
      <span className="type-meta text-[0.6875rem] text-fg-secondary">{t('chains.transitInboundLabel')}</span>
      <div data-testid={`hop-transit-inbound-${index}`} className="min-w-0 w-full">
        <Select
          id={`hop-transit-inbound-${index}`}
          size="sm"
          disabled={!canMutate}
          ariaLabel={`${t('chains.transitInboundLabel')} ${t('chains.hopBadge', { index })}`}
          value={value}
          onValueChange={onChange}
        >
          {transitInbounds.map((tin) => {
            const optionValue = tin.is_default ? '' : tin.tag;
            const label = tin.is_default
              ? isAutoFallback && resolvedInbound && !resolvedInbound.is_default
                ? t('chains.transitInboundAutoResolvedOption', {
                    tag: resolvedInbound.tag,
                    transport: resolvedInbound.transport,
                    port: resolvedInbound.listen_port,
                  })
                : t('chains.transitInboundAutoPrimaryOption', {
                    transport: tin.transport,
                    port: tin.listen_port,
                  })
              : `${tin.tag} (${tin.transport} · :${tin.listen_port})${
                  prevCoreType === 'xray' && tin.protocol.toLowerCase() === 'anytls'
                    ? ` · ${t('chains.transitInboundSingboxOnlySuffix')}`
                    : ''
                }${tin.enabled ? '' : ` · ${t('chains.transitInboundDisabledSuffix')}`}`;
            return (
              <option key={optionValue || '__primary__'} value={optionValue}>
                {label}
              </option>
            );
          })}
          {missingTag ? (
            <option value={value}>{t('chains.transitInboundMissingOption', { tag: value })}</option>
          ) : null}
        </Select>
      </div>
      {showAutoResolvedHint && resolvedInbound ? (
        <span
          data-testid={`hop-transit-inbound-auto-resolved-${index}`}
          className="type-meta truncate text-[0.6875rem] text-series-teal"
        >
          {t('chains.transitInboundAutoResolvedHint', {
            tag: resolvedInbound.tag,
            transport: resolvedInbound.transport,
            port: resolvedInbound.listen_port,
          })}
        </span>
      ) : null}
      {showFallbackSelect && onFallbackChange ? (
        <div className="mt-1 flex flex-col gap-1">
          <span className="type-meta text-[0.6875rem] text-fg-secondary">
            {t('chains.fallbackTransitInboundLabel')}
          </span>
          <div data-testid={`hop-fallback-transit-inbound-${index}`} className="min-w-0 w-full">
            <Select
              id={`hop-fallback-transit-inbound-${index}`}
              size="sm"
              disabled={!canMutate}
              ariaLabel={`${t('chains.fallbackTransitInboundLabel')} ${t('chains.hopBadge', { index })}`}
              value={fallbackValue}
              onValueChange={onFallbackChange}
            >
              <option value="">{t('chains.fallbackTransitNoneOption')}</option>
              {transitInbounds
                .filter((tin) => !tin.is_default && tin.tag !== '')
                .map((tin) => {
                  const isSameAsPrimary = tin.tag === effectivePrimaryTag;
                  const suffixes: string[] = [];
                  if (isSameAsPrimary) suffixes.push(t('chains.fallbackTransitSameAsPrimarySuffix'));
                  if (prevCoreType === 'xray' && tin.protocol.toLowerCase() === 'anytls') {
                    suffixes.push(t('chains.transitInboundSingboxOnlySuffix'));
                  }
                  if (!tin.enabled) suffixes.push(t('chains.transitInboundDisabledSuffix'));
                  const suffixStr = suffixes.length > 0 ? ` · ${suffixes.join(' · ')}` : '';
                  return (
                    <option key={tin.tag} value={tin.tag} disabled={isSameAsPrimary}>
                      {`${tin.tag} (${tin.transport} · :${tin.listen_port})${suffixStr}`}
                    </option>
                  );
                })}
              {missingFallbackTag ? (
                <option value={fallbackValue}>
                  {t('chains.transitInboundMissingOption', { tag: fallbackValue })}
                </option>
              ) : null}
            </Select>
          </div>
        </div>
      ) : null}
      {canMutate && showCreateCompatibleAction && onCreateCompatible ? (
        <Button
          type="button"
          variant="secondary"
          size="sm"
          loading={creatingCompatible}
          disabled={creatingCompatible}
          leftIcon={<Plus size={12} />}
          data-testid={`hop-create-compatible-transit-${index}`}
          onClick={(e) => {
            e.stopPropagation();
            onCreateCompatible();
          }}
          className="mt-0.5 w-full justify-center text-[0.6875rem]"
        >
          {creatingCompatible
            ? t('chains.createCompatibleTransitCreating')
            : t('chains.createCompatibleTransitBtn')}
        </Button>
      ) : null}
    </div>
  );
}
