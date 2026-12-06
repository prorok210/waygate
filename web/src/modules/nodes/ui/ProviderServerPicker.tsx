import { useMemo, useState } from 'react';
import type { CloudServerDTO } from '@/api/types';
import {
  Button,
  InlineAlertBanner,
  Refresh,
  Search,
  Select,
  Skeleton,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import type { SelectOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  filterCloudServers,
  findMatchingCloudServerByIP,
  getMissingServerIpsPatch,
} from '../model/serverDiscovery';

export interface ProviderServerPickerProps {
  idPrefix: string;
  expanded: boolean;
  servers: CloudServerDTO[];
  selectedServerId: string;
  nodePublicIpv4?: string;
  nodePublicIpv6?: string;
  loading?: boolean;
  refreshing?: boolean;
  error?: string | null;
  fillingIps?: boolean;
  onExpand: () => void;
  onRefresh: () => void;
  onSelectServer: (server: CloudServerDTO) => void;
  onFillNodeIps?: (ips: { public_ipv4?: string; public_ipv6?: string }) => void;
}

export function ProviderServerPicker({
  idPrefix,
  expanded,
  servers,
  selectedServerId,
  nodePublicIpv4,
  nodePublicIpv6,
  loading = false,
  refreshing = false,
  error = null,
  fillingIps = false,
  onExpand,
  onRefresh,
  onSelectServer,
  onFillNodeIps,
}: ProviderServerPickerProps) {
  const { t } = useI18n();
  const [searchQuery, setSearchQuery] = useState('');
  const [notMatchedIpNotice, setNotMatchedIpNotice] = useState<string | null>(null);

  const matchedByIp = useMemo(
    () => findMatchingCloudServerByIP(servers, nodePublicIpv4, nodePublicIpv6),
    [servers, nodePublicIpv4, nodePublicIpv6],
  );

  const filteredServers = useMemo(() => filterCloudServers(servers, searchQuery), [servers, searchQuery]);

  const selectedServer = useMemo(
    () => servers.find((s) => s.id === selectedServerId.trim()) ?? null,
    [servers, selectedServerId],
  );

  const options = useMemo<SelectOption[]>(() => {
    const list = [...filteredServers];
    if (selectedServer && !list.some((s) => s.id === selectedServer.id)) {
      list.unshift(selectedServer);
    }
    return list.map((srv) => {
      const primaryIp = srv.public_ipv4 || srv.public_ipv6 || srv.id;
      const isMatch = matchedByIp?.id === srv.id;
      return {
        value: srv.id,
        label: `${srv.name} — ${primaryIp}`,
        description: [
          srv.location || srv.datacenter,
          srv.server_type,
          srv.status,
          isMatch ? t('nodes.serverDiscovery.matchedTag') : '',
        ]
          .filter(Boolean)
          .join(' · '),
      };
    });
  }, [filteredServers, matchedByIp?.id, selectedServer, t]);

  const missingIps = useMemo(
    () => getMissingServerIpsPatch(selectedServer, nodePublicIpv4, nodePublicIpv6),
    [selectedServer, nodePublicIpv4, nodePublicIpv6],
  );

  const hasNodeIp = Boolean((nodePublicIpv4 ?? '').trim() || (nodePublicIpv6 ?? '').trim());
  const selectId = `${idPrefix}-server-picker`;
  const searchId = `${idPrefix}-server-search`;

  const handleFindByIp = () => {
    if (matchedByIp) {
      setNotMatchedIpNotice(null);
      setSearchQuery('');
      onSelectServer(matchedByIp);
      return;
    }
    const displayIp = (nodePublicIpv4 ?? '').trim() || (nodePublicIpv6 ?? '').trim();
    setNotMatchedIpNotice(displayIp);
  };

  if (!expanded) {
    return (
      <div
        data-testid={`${idPrefix}-server-discovery`}
        className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line-divider bg-input/40 px-3.5 py-2.5"
      >
        <Button
          type="button"
          variant="secondary"
          size="sm"
          leftIcon={<Search size={13} />}
          onClick={onExpand}
        >
          {t('nodes.serverDiscovery.pickerLabel')}
        </Button>
      </div>
    );
  }

  return (
    <div
      data-testid={`${idPrefix}-server-discovery`}
      className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/50 p-3.5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <label htmlFor={selectId} className="type-table font-medium text-fg">
            {t('nodes.serverDiscovery.pickerLabel')}
          </label>
          {matchedByIp ? (
            <StatusBadge tone="ok" size="sm" label={t('nodes.serverDiscovery.matchedTag')} />
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {hasNodeIp && servers.length > 0 ? (
            <Button type="button" variant="secondary" size="sm" onClick={handleFindByIp}>
              {t('nodes.serverDiscovery.findByIp')}
            </Button>
          ) : null}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            leftIcon={<Refresh size={13} />}
            loading={refreshing}
            onClick={() => {
              setNotMatchedIpNotice(null);
              onRefresh();
            }}
          >
            {t('nodes.serverDiscovery.refresh')}
          </Button>
        </div>
      </div>

      {loading && servers.length === 0 ? (
        <div
          role="status"
          className="flex flex-col gap-2"
          aria-busy="true"
          aria-label={t('nodes.serverDiscovery.loading')}
        >
          <Skeleton height="36px" />
          <span className="type-meta text-fg-muted">{t('nodes.serverDiscovery.loading')}</span>
        </div>
      ) : null}

      {error ? (
        <InlineAlertBanner
          severity="error"
          title={t('nodes.serverDiscovery.errorPrefix')}
          message={error}
          action={{
            label: t('nodes.serverDiscovery.refresh'),
            onClick: onRefresh,
            loading: refreshing,
          }}
        />
      ) : null}

      {!loading && !error && servers.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('nodes.serverDiscovery.empty')}</p>
      ) : null}

      {servers.length > 0 ? (
        <div className="flex flex-col gap-2">
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div className="relative flex items-center">
              <Search size={14} className="pointer-events-none absolute left-3 text-fg-muted" />
              <TextInput
                id={searchId}
                aria-label={t('nodes.serverDiscovery.searchAriaLabel')}
                placeholder={t('nodes.serverDiscovery.searchPlaceholder')}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-8"
              />
            </div>

            <Select
              id={selectId}
              ariaLabel={t('nodes.serverDiscovery.pickerLabel')}
              value={selectedServer?.id ?? ''}
              placeholder={t('nodes.serverDiscovery.pickerPlaceholder')}
              options={options}
              onValueChange={(nextId) => {
                const srv = servers.find((s) => s.id === nextId);
                if (srv) {
                  setNotMatchedIpNotice(null);
                  setSearchQuery('');
                  onSelectServer(srv);
                }
              }}
            />
          </div>

          {searchQuery.trim() && filteredServers.length === 0 ? (
            <p className="type-meta text-fg-muted">
              {t('nodes.serverDiscovery.emptyFiltered', { query: searchQuery.trim() })}
            </p>
          ) : null}

          {matchedByIp ? (
            <p className="type-meta text-ok">
              {t('nodes.serverDiscovery.ipMatchedBanner', {
                name: matchedByIp.name,
                ip: matchedByIp.public_ipv4 || matchedByIp.public_ipv6 || matchedByIp.id,
              })}
            </p>
          ) : null}

          {notMatchedIpNotice ? (
            <p className="type-meta text-warn" role="status">
              {t('nodes.serverDiscovery.ipNotMatched', { ip: notMatchedIpNotice })}
            </p>
          ) : null}

          {missingIps && onFillNodeIps && selectedServer ? (
            <InlineAlertBanner
              severity="info"
              message={t('nodes.serverDiscovery.prefillIpsPrompt', {
                name: selectedServer.name,
                ips: [missingIps.public_ipv4, missingIps.public_ipv6].filter(Boolean).join(' / '),
              })}
              action={{
                label: t('nodes.serverDiscovery.prefillIpsButton'),
                onClick: () => onFillNodeIps(missingIps),
                loading: fillingIps,
              }}
            />
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
