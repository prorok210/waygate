import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { useI18n } from '@/i18n';
import { isReverseTunnelNode } from '../model/nodeValidation';
import { NodeConnectionBadge } from './NodeConnectionBadge';

export interface NodeEndpointsCellProps {
  node: Pick<
    NodeDTO,
    | 'id'
    | 'public_ipv4'
    | 'public_ipv6'
    | 'public_domain'
    | 'wg_ip'
    | 'agent_addr'
    | 'connection_mode'
    | 'tunnel'
  >;
  variant?: 'table' | 'mobile';
}

export function NodeEndpointsCell({ node, variant = 'table' }: NodeEndpointsCellProps) {
  const { t } = useI18n();
  const isMobile = variant === 'mobile';
  const prefix = isMobile ? 'mobile-node-endpoint' : 'node-endpoint';
  const publicDomain = node.public_domain?.trim();
  const publicIpv6 = node.public_ipv6?.trim();
  const privateLabel = t('nodes.header.wg0Label');
  const primaryLine = isMobile
    ? `${node.public_ipv4 || '—'}${node.wg_ip ? ` · ${privateLabel} ${node.wg_ip}` : ''}`
    : node.public_ipv4 || '—';
  const hasPrimaryValue = Boolean(node.public_ipv4 || (isMobile && node.wg_ip));

  return (
    <div
      data-testid={isMobile ? undefined : `node-endpoints-${node.id}`}
      className={cn('flex min-w-0 flex-col gap-0.5', !isMobile && 'max-w-[215px]')}
    >
      <div className={cn('flex min-w-0 items-center gap-1.5', !isMobile && 'min-h-5')}>
        <span
          translate="no"
          className={cn(
            'type-mono-sm font-medium',
            isMobile ? 'truncate' : 'shrink-0 whitespace-nowrap',
            hasPrimaryValue ? 'text-fg' : 'text-fg-muted',
          )}
          title={hasPrimaryValue ? primaryLine : undefined}
        >
          {primaryLine}
        </span>
        {publicDomain ? (
          <>
            <span aria-hidden="true" className="shrink-0 text-fg-muted">
              ·
            </span>
            <span
              translate="no"
              data-testid={`${prefix}-domain-${node.id}`}
              className="type-mono-sm min-w-0 truncate text-fg-secondary"
              title={publicDomain}
            >
              {publicDomain}
            </span>
          </>
        ) : null}
      </div>

      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
        {isReverseTunnelNode(node) ? (
          <NodeConnectionBadge node={node} compact />
        ) : (
          <span
            translate="no"
            className="type-mono-sm truncate text-fg-muted"
            title={`mTLS ${node.agent_addr}`}
          >
            mTLS {node.agent_addr}
          </span>
        )}
        {publicIpv6 ? (
          <span
            translate="no"
            data-testid={`${prefix}-ipv6-${node.id}`}
            className="type-mono-sm truncate text-fg-muted"
            title={publicIpv6}
          >
            {publicIpv6}
          </span>
        ) : null}
      </div>
    </div>
  );
}
