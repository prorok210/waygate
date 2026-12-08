import type { ProviderCapabilitiesDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { HoverPopover, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { listProviderCapabilities } from '../model/providerHelpers';

export interface ProviderCapabilityBadgesProps {
  capabilities: ProviderCapabilitiesDTO;
  ariaLabel?: string;
  className?: string;
}

export function ProviderCapabilityBadges({
  capabilities,
  ariaLabel,
  className,
}: ProviderCapabilityBadgesProps) {
  const { t } = useI18n();
  const items = listProviderCapabilities(capabilities);
  if (items.length === 0) return null;

  return (
    <ul
      aria-label={ariaLabel ?? t('providers.cardCapabilitiesLabel')}
      className={cn('flex flex-wrap gap-1.5', className)}
    >
      {items.map((cap) => {
        const label = t(cap.labelKey);
        const help = t(cap.helpKey);
        return (
          <li key={cap.id}>
            <HoverPopover
              openDelay={120}
              closeDelay={120}
              side="top"
              align="start"
              contentTestId={`capability-help-${cap.id}`}
              contentClassName="w-[260px] max-w-[calc(100vw-24px)]"
              onContentClick={(e) => e.stopPropagation()}
              trigger={
                <button
                  type="button"
                  data-testid={`capability-badge-${cap.id}`}
                  aria-label={label}
                  onClick={(e) => e.stopPropagation()}
                  className="inline-flex cursor-help rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
                >
                  <StatusBadge tone={cap.tone} label={label} size="sm" />
                </button>
              }
            >
              <div className="flex flex-col gap-1">
                <span className="type-table font-semibold text-fg">{label}</span>
                <p className="type-meta text-fg-secondary">{help}</p>
              </div>
            </HoverPopover>
          </li>
        );
      })}
    </ul>
  );
}
