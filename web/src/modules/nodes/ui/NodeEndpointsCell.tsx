import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { Check, Copy, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeEndpointsCellProps {
  node: Pick<Schemas['NodeDTO'], 'id' | 'public_ipv4' | 'public_ipv6' | 'public_domain'>;
  variant?: 'table' | 'mobile';
}

interface CopyableEndpointProps {
  value: string;
  testId?: string;
  className?: string;
  copied: boolean;
  copyLabel: string;
  onCopy: () => void;
}

function CopyableEndpoint({ value, testId, className, copied, copyLabel, onCopy }: CopyableEndpointProps) {
  return (
    <button
      type="button"
      data-testid={testId}
      translate="no"
      title={`${copyLabel}: ${value}`}
      aria-label={`${copyLabel} ${value}`}
      onClick={(event) => {
        event.stopPropagation();
        onCopy();
      }}
      className={cn(
        'waygate-touch-target group type-mono-sm inline-flex max-w-full min-w-0 items-center gap-1 rounded-sm px-1 -mx-1 py-0.5 text-left whitespace-nowrap transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:text-accent-signal',
        className,
      )}
    >
      <span className="max-w-[132px] truncate xl:max-w-none">{value}</span>
      {copied ? (
        <Check size={11} className="shrink-0 text-ok" aria-hidden="true" />
      ) : (
        <Copy
          size={11}
          className="shrink-0 text-fg-muted opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
          aria-hidden="true"
        />
      )}
    </button>
  );
}

export function NodeEndpointsCell({ node, variant = 'table' }: NodeEndpointsCellProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: (label) => toast({ severity: 'success', title: t('common.copied', { label }) }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });
  const isMobile = variant === 'mobile';
  const prefix = isMobile ? 'mobile-node-endpoint' : 'node-endpoint';
  const publicIpv4 = node.public_ipv4?.trim() || '';
  const publicDomain = node.public_domain?.trim() || '';
  const publicIpv6 = node.public_ipv6?.trim() || '';
  const copyLabel = t('common.copy');

  if (isMobile) {
    return (
      <div className="flex min-w-0 flex-col items-start gap-0.5">
        {publicIpv4 ? (
          <span translate="no" className="type-mono-sm font-medium whitespace-nowrap text-fg">
            {publicIpv4}
          </span>
        ) : (
          <span className="type-mono-sm text-fg-muted">—</span>
        )}
        {publicIpv6 ? (
          <span
            data-testid={`${prefix}-ipv6-${node.id}`}
            translate="no"
            className="type-mono-sm whitespace-nowrap text-fg-muted"
          >
            {publicIpv6}
          </span>
        ) : null}
        {publicDomain ? (
          <span
            data-testid={`${prefix}-domain-${node.id}`}
            translate="no"
            className="type-mono-sm max-w-full truncate text-fg-secondary"
          >
            {publicDomain}
          </span>
        ) : null}
      </div>
    );
  }

  return (
    <div data-testid={`node-endpoints-${node.id}`} className="flex min-w-0 flex-col items-start gap-0.5">
      {publicIpv4 ? (
        <CopyableEndpoint
          value={publicIpv4}
          className="font-medium text-fg"
          copied={copiedKey === 'ipv4'}
          copyLabel={copyLabel}
          onCopy={() => void copy('ipv4', publicIpv4)}
        />
      ) : (
        <span className="type-mono-sm text-fg-muted">—</span>
      )}

      {publicIpv6 ? (
        <CopyableEndpoint
          value={publicIpv6}
          testId={`${prefix}-ipv6-${node.id}`}
          className="text-fg-muted"
          copied={copiedKey === 'ipv6'}
          copyLabel={copyLabel}
          onCopy={() => void copy('ipv6', publicIpv6)}
        />
      ) : null}

      {publicDomain ? (
        <CopyableEndpoint
          value={publicDomain}
          testId={`${prefix}-domain-${node.id}`}
          className="text-fg-secondary"
          copied={copiedKey === 'domain'}
          copyLabel={copyLabel}
          onCopy={() => void copy('domain', publicDomain)}
        />
      ) : null}
    </div>
  );
}
