import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { formatUptime } from '@/common/format';
import { LiveDot, PillLabel, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { isReverseTunnelNode } from '../model/nodeValidation';

export interface NodeConnectionBadgeProps {
  node: Pick<NodeDTO, 'id' | 'connection_mode' | 'tunnel'>;
  compact?: boolean;
}

export function NodeConnectionBadge({ node, compact = false }: NodeConnectionBadgeProps) {
  const { t } = useI18n();
  const reverse = isReverseTunnelNode(node);

  if (!reverse) {
    return (
      <span
        data-testid={`node-conn-mode-${node.id}`}
        className="inline-flex h-5 shrink-0 items-center rounded-sm bg-capsule px-1.5 text-[0.6875rem] leading-none font-medium text-fg-muted"
      >
        <PillLabel>{t('nodes.tunnel.modeDirect')}</PillLabel>
      </span>
    );
  }

  const connected = Boolean(node.tunnel?.connected);
  const transportLabel =
    node.tunnel?.transport === 'wss' ? t('nodes.tunnel.transportWss') : t('nodes.tunnel.transportMtls');
  const uptimeLabel =
    connected && typeof node.tunnel?.uptime_sec === 'number'
      ? t('nodes.tunnel.uptime', { duration: formatUptime(node.tunnel.uptime_sec) })
      : null;

  if (compact) {
    return (
      <span
        data-testid={`node-conn-mode-${node.id}`}
        className="inline-flex flex-wrap items-center gap-1.5 text-[0.75rem] leading-tight whitespace-nowrap"
      >
        <span
          className={cn(
            'inline-flex items-center gap-1.5 font-medium',
            connected ? 'text-series-teal' : 'text-fg-muted',
          )}
        >
          <LiveDot tone={connected ? 'ok' : 'muted'} live={connected} size="sm" />
          <span>
            {connected
              ? t('nodes.tunnel.peerLabel', { transport: transportLabel })
              : t('nodes.tunnel.modeReverse')}
          </span>
        </span>
        {uptimeLabel ? (
          <span data-testid={`node-tunnel-uptime-${node.id}`} className="type-mono-sm text-fg-muted">
            · {uptimeLabel}
          </span>
        ) : null}
      </span>
    );
  }

  return (
    <span data-testid={`node-conn-mode-${node.id}`} className="inline-flex flex-wrap items-center gap-1.5">
      <StatusBadge
        tone={connected ? 'teal' : 'muted'}
        size="sm"
        label={
          connected ? `${t('nodes.tunnel.modeReverse')} · ${transportLabel}` : t('nodes.tunnel.disconnected')
        }
      />
      {uptimeLabel ? (
        <span data-testid={`node-tunnel-uptime-${node.id}`} className="type-mono-sm text-fg-muted">
          {uptimeLabel}
        </span>
      ) : null}
    </span>
  );
}
