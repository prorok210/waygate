import type { CloudServerDTO } from '@/api/types';
import { StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatCloudVmStatusLabel, getCloudVmStatusTone } from '../model/serverDiscovery';

export interface SelectedServerSummaryCardProps {
  idPrefix: string;
  server: CloudServerDTO;
}

export function SelectedServerSummaryCard({ idPrefix, server }: SelectedServerSummaryCardProps) {
  const { t } = useI18n();
  const location = server.datacenter || server.location;

  return (
    <div
      data-testid={`${idPrefix}-selected-server-summary`}
      className="flex flex-col gap-2 rounded-md border border-line-hairline bg-elevated/45 px-3 py-2"
    >
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
        <div className="flex min-w-0 items-center gap-2">
          <StatusBadge
            tone={getCloudVmStatusTone(server.status)}
            size="sm"
            label={formatCloudVmStatusLabel(server.status, t)}
            className="shrink-0"
          />
          <span translate="no" className="type-mono-sm truncate font-medium text-fg">
            {server.name}
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {location ? (
            <span
              translate="no"
              className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-secondary"
            >
              {location}
            </span>
          ) : null}
          {server.server_type ? (
            <span
              translate="no"
              className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-secondary"
            >
              {server.server_type}
            </span>
          ) : null}
          <span translate="no" className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-muted">
            #{server.id}
          </span>
        </div>
      </div>
      {server.public_ipv4 || server.public_ipv6 ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line-hairline pt-1.5">
          {server.public_ipv4 ? (
            <span className="inline-flex items-center gap-1.5 text-[0.75rem]">
              <span className="font-medium text-fg-muted">IPv4</span>
              <span translate="no" className="type-mono-sm text-fg-secondary">
                {server.public_ipv4}
              </span>
            </span>
          ) : null}
          {server.public_ipv6 ? (
            <span className="inline-flex items-center gap-1.5 text-[0.75rem]">
              <span className="font-medium text-fg-muted">IPv6</span>
              <span translate="no" className="type-mono-sm text-fg-secondary">
                {server.public_ipv6}
              </span>
            </span>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
