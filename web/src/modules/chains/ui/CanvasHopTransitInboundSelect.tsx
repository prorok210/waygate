import type { TransitInboundDescriptor } from '@/api/types';
import { Button, Plus, Select } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface CanvasHopTransitInboundSelectProps {
  index: number;
  value: string;
  transitInbounds: readonly TransitInboundDescriptor[];
  resolvedInbound?: TransitInboundDescriptor | null;
  isAutoFallback?: boolean;
  showCreateCompatibleAction?: boolean;
  creatingCompatible?: boolean;
  onChange: (nextTag: string) => void;
  onCreateCompatible?: () => void;
}

export function CanvasHopTransitInboundSelect({
  index,
  value,
  transitInbounds,
  resolvedInbound = null,
  isAutoFallback = false,
  showCreateCompatibleAction = false,
  creatingCompatible = false,
  onChange,
  onCreateCompatible,
}: CanvasHopTransitInboundSelectProps) {
  const { t } = useI18n();
  const trimmed = value.trim();
  const missingTag = trimmed !== '' && !transitInbounds.some((item) => item.tag === trimmed);
  const showAutoResolvedHint =
    trimmed === '' && isAutoFallback && resolvedInbound !== null && !resolvedInbound.is_default;

  return (
    <div className="flex flex-col gap-1" onClick={(e) => e.stopPropagation()}>
      <span className="type-meta text-[0.6875rem] text-fg-secondary">{t('chains.transitInboundLabel')}</span>
      <div data-testid={`hop-transit-inbound-${index}`} className="min-w-0 w-full">
        <Select
          id={`hop-transit-inbound-${index}`}
          size="sm"
          ariaLabel={`${t('chains.transitInboundLabel')} Hop ${index}`}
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
                  tin.enabled ? '' : ` · ${t('chains.transitInboundDisabledSuffix')}`
                }`;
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
      {showCreateCompatibleAction && onCreateCompatible ? (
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
