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
  const privateLabel = t('nodes.header.wg0Label');
  const primaryLine = isMobile
    ? `${node.public_ipv4 || '—'}${node.wg_ip ? ` · ${privateLabel} ${node.wg_ip}` : ''}`
    : node.public_ipv4 || '—';
  const hasPrimaryValue = Boolean(node.public_ipv4 || (isMobile && node.wg_ip));

  const secondaryEndpoints = [
    { key: 'ipv6', value: node.public_ipv6?.trim() },
    { key: 'domain', value: publicDomain },
  ].filter((entry): entry is { key: string; value: string } => Boolean(entry.value));

  return (
    <div
      data-testid={isMobile ? undefined : `node-endpoints-${node.id}`}
      className={cn('flex min-w-0 flex-col gap-0.5', !isMobile && 'max-w-[240px]')}
    >
      <div className={cn('flex min-w-0 items-center', !isMobile && 'min-h-5')}>
        <span
          translate="no"
          className={cn('type-mono-sm truncate', hasPrimaryValue ? 'text-fg' : 'text-fg-muted')}
          title={hasPrimaryValue ? primaryLine : undefined}
        >
          {primaryLine}
        </span>
      </div>
      {secondaryEndpoints.map((entry) => (
        <span
          key={entry.key}
          translate="no"
          data-testid={`${prefix}-${entry.key}-${node.id}`}
          className="type-mono-sm truncate text-fg-secondary"
          title={entry.value}
        >
          {entry.value}
        </span>
      ))}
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
    </div>
  );
}
