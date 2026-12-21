import type { ProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { CloseIcon } from '@/common/ui';
import { ProviderLogo } from '@/modules/providers';

export function BoundProviderHeader({
  provider,
  descriptor,
  fallbackId,
}: {
  provider?: ProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  fallbackId: string;
}) {
  const name = provider?.name ?? `#${fallbackId}`;
  const kindLabel = descriptor?.display_name ?? provider?.kind ?? '';
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <ProviderLogo
        kind={provider?.kind ?? descriptor?.kind ?? ''}
        category={provider?.category}
        source={descriptor?.source}
        size="xs"
        className="shrink-0"
      />
      <span translate="no" className="truncate text-[0.8125rem] font-medium text-fg">
        {name}
      </span>
      {kindLabel ? (
        <span translate="no" className="type-mono-sm truncate text-fg-muted">
          {kindLabel}
        </span>
      ) : null}
    </div>
  );
}

export function UnbindProviderButton({
  testId,
  label,
  disabled,
  onClick,
}: {
  testId: string;
  label: string;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      data-testid={testId}
      aria-label={label}
      title={label}
      onClick={onClick}
      className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-crit-tint hover:text-crit focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-45"
    >
      <CloseIcon size={13} />
    </button>
  );
}
