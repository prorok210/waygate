import type { Schemas } from '@/api/types';
import { CopyableValue } from '@/common/ui';

export interface NodeEndpointsCellProps {
  node: Pick<Schemas['NodeDTO'], 'id' | 'public_ipv4' | 'public_ipv6' | 'public_domain'>;
  variant?: 'table' | 'mobile';
}

export function NodeEndpointsCell({ node, variant = 'table' }: NodeEndpointsCellProps) {
  const isMobile = variant === 'mobile';
  const prefix = isMobile ? 'mobile-node-endpoint' : 'node-endpoint';
  const publicIpv4 = node.public_ipv4?.trim() || '';
  const publicDomain = node.public_domain?.trim() || '';
  const publicIpv6 = node.public_ipv6?.trim() || '';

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
      <CopyableValue
        value={publicIpv4}
        className="font-medium text-fg"
        valueClassName="max-w-[132px] xl:max-w-none"
      />

      {publicIpv6 ? (
        <CopyableValue
          value={publicIpv6}
          testId={`${prefix}-ipv6-${node.id}`}
          className="text-fg-muted"
          valueClassName="max-w-[132px] xl:max-w-none"
        />
      ) : null}

      {publicDomain ? (
        <CopyableValue
          value={publicDomain}
          testId={`${prefix}-domain-${node.id}`}
          className="text-fg-secondary"
          valueClassName="max-w-[132px] xl:max-w-none"
        />
      ) : null}
    </div>
  );
}
