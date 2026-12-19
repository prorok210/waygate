import type { TransitInboundDescriptor } from '@/api/types';
import { Select } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface CanvasHopTransitInboundSelectProps {
  index: number;
  value: string;
  transitInbounds: readonly TransitInboundDescriptor[];
  onChange: (nextTag: string) => void;
}

export function CanvasHopTransitInboundSelect({
  index,
  value,
  transitInbounds,
  onChange,
}: CanvasHopTransitInboundSelectProps) {
  const { t } = useI18n();
  const trimmed = value.trim();
  const missingTag = trimmed !== '' && !transitInbounds.some((item) => item.tag === trimmed);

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
              ? t('chains.transitInboundDefaultOption', {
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
    </div>
  );
}
