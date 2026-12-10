import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import type { CloudServerDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Combobox, InlineAlertBanner, Refresh, Skeleton, StatusBadge } from '@/common/ui';
import type { ComboboxOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  type BoundServerInfo,
  findMatchingCloudServerByIP,
  getCloudVmStatusTone,
  getMissingServerIpsPatch,
} from '../model/serverDiscovery';

export interface ProviderServerPickerProps {
  idPrefix: string;
  variant?: 'card' | 'embedded';
  showIpMatchActions?: boolean;
  headerLeft?: ReactNode;
  headerTrailingAction?: ReactNode;
  providerCaption?: string;
  servers: CloudServerDTO[];
  boundServers?: ReadonlyMap<string, BoundServerInfo>;
  selectedServerId: string;
  selectedServerFallback?: CloudServerDTO | null;
  hasRequested?: boolean;
  nodePublicIpv4?: string;
  nodePublicIpv6?: string;
  loading?: boolean;
  refreshing?: boolean;
  error?: string | null;
  fillingIps?: boolean;
  onRequestLoad?: () => void;
  onLoadServers?: () => Promise<CloudServerDTO[] | null>;
  onRefresh: () => void;
  onSelectServer: (server: CloudServerDTO) => void;
  onClearServer?: () => void;
  onFillNodeIps?: (ips: { public_ipv4?: string; public_ipv6?: string }) => void;
  inlineOption?: ReactNode;
  children?: ReactNode;
}

export function ProviderServerPicker({
  idPrefix,
  variant = 'card',
  showIpMatchActions,
  headerLeft,
  headerTrailingAction,
  providerCaption,
  servers,
  boundServers,
  selectedServerId,
  selectedServerFallback = null,
  hasRequested = true,
  nodePublicIpv4,
  nodePublicIpv6,
  loading = false,
  refreshing = false,
  error = null,
  fillingIps = false,
  onRequestLoad,
  onLoadServers,
  onRefresh,
  onSelectServer,
  onClearServer,
  onFillNodeIps,
  inlineOption,
  children,
}: ProviderServerPickerProps) {
  const { t } = useI18n();
  const [notMatchedIpNotice, setNotMatchedIpNotice] = useState<string | null>(null);
  const isEmbedded = variant === 'embedded';
  const enableIpMatch = showIpMatchActions ?? !isEmbedded;

  const matchedByIp = useMemo(
    () =>
      enableIpMatch
        ? findMatchingCloudServerByIP(servers, nodePublicIpv4, nodePublicIpv6, boundServers)
        : null,
    [enableIpMatch, servers, nodePublicIpv4, nodePublicIpv6, boundServers],
  );

  const isLazy = Boolean(onRequestLoad);
  const selectedServer = useMemo(
    () => servers.find((s) => s.id === selectedServerId.trim()) ?? null,
    [servers, selectedServerId],
  );
  const displayedSelectedServer = useMemo(() => {
    if (selectedServer) return selectedServer;
    const trimmed = selectedServerId.trim();
    if (trimmed && selectedServerFallback && selectedServerFallback.id === trimmed) {
      return selectedServerFallback;
    }
    return null;
  }, [selectedServer, selectedServerFallback, selectedServerId]);

  const allServersBound = useMemo(
    () => servers.length > 0 && servers.every((srv) => boundServers?.has(srv.id)),
    [servers, boundServers],
  );

  const options = useMemo<ComboboxOption[]>(() => {
    return servers.map((srv) => {
      const isMatch = enableIpMatch && matchedByIp?.id === srv.id;
      const bound = boundServers?.get(srv.id);
      return {
        value: srv.id,
        label: srv.name,
        disabled: Boolean(bound),
        keywords: [
          srv.id,
          srv.name,
          srv.public_ipv4,
          srv.public_ipv6,
          srv.datacenter,
          srv.location,
          srv.server_type,
          srv.status,
        ]
          .filter(Boolean)
          .join(' '),
        description: [
          bound ? t('nodes.serverDiscovery.boundToNodeTag', { node: bound.nodeName }) : '',
          srv.public_ipv4,
          srv.public_ipv6,
          srv.location || srv.datacenter,
          srv.server_type,
          srv.status,
          !bound && isMatch ? t('nodes.serverDiscovery.matchedTag') : '',
        ]
          .filter(Boolean)
          .join(' · '),
      };
    });
  }, [boundServers, enableIpMatch, matchedByIp?.id, servers, t]);

  const missingIps = useMemo(
    () => getMissingServerIpsPatch(displayedSelectedServer, nodePublicIpv4, nodePublicIpv6),
    [displayedSelectedServer, nodePublicIpv4, nodePublicIpv6],
  );

  const hasNodeIp = Boolean((nodePublicIpv4 ?? '').trim() || (nodePublicIpv6 ?? '').trim());
  const selectId = `${idPrefix}-server-picker`;
  const trimmedSelectedId = selectedServerId.trim();
  const comboboxValue = displayedSelectedServer?.id ?? (!hasRequested ? trimmedSelectedId : '');
  const comboboxSelectedLabel =
    displayedSelectedServer?.name ??
    (!hasRequested && trimmedSelectedId ? `#${trimmedSelectedId}` : undefined);

  const handleFindByIp = async () => {
    let candidates = servers;
    if (!hasRequested && onLoadServers) {
      const loaded = await onLoadServers();
      if (!loaded) return;
      candidates = loaded;
    }
    const match = findMatchingCloudServerByIP(candidates, nodePublicIpv4, nodePublicIpv6, boundServers);
    if (match) {
      setNotMatchedIpNotice(null);
      onSelectServer(match);
      return;
    }
    const displayIp = (nodePublicIpv4 ?? '').trim() || (nodePublicIpv6 ?? '').trim();
    setNotMatchedIpNotice(displayIp);
  };

  const handleSelectValueChange = (nextId: string) => {
    if (!nextId) {
      setNotMatchedIpNotice(null);
      onClearServer?.();
      return;
    }
    const srv = servers.find((s) => s.id === nextId);
    if (srv && !boundServers?.has(srv.id)) {
      setNotMatchedIpNotice(null);
      onSelectServer(srv);
    }
  };

  const handleRefresh = () => {
    setNotMatchedIpNotice(null);
    onRefresh();
  };

  const serverCombobox = (
    <Combobox
      id={selectId}
      ariaLabel={t('nodes.serverDiscovery.pickerLabel')}
      value={comboboxValue}
      selectedLabel={comboboxSelectedLabel}
      placeholder={t('nodes.serverDiscovery.pickerPlaceholder')}
      emptyText={loading ? t('nodes.serverDiscovery.loading') : t('nodes.serverDiscovery.emptySearchGeneric')}
      clearLabel={t('nodes.serverDiscovery.selectedServerClear')}
      options={options}
      onOpenChange={
        onRequestLoad
          ? (nextOpen) => {
              if (nextOpen) onRequestLoad();
            }
          : undefined
      }
      onValueChange={handleSelectValueChange}
    />
  );

  const serverAlerts = (
    <>
      {error ? (
        <InlineAlertBanner
          severity="error"
          title={t('nodes.serverDiscovery.errorPrefix')}
          message={error}
          action={{
            label: t('nodes.serverDiscovery.refresh'),
            onClick: handleRefresh,
            loading: refreshing,
          }}
        />
      ) : null}

      {allServersBound && !selectedServer ? (
        <InlineAlertBanner severity="info" message={t('nodes.serverDiscovery.allServersBoundNotice')} />
      ) : null}

      {matchedByIp && selectedServer?.id !== matchedByIp.id ? (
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

      {missingIps && onFillNodeIps && displayedSelectedServer ? (
        <InlineAlertBanner
          severity="info"
          message={t('nodes.serverDiscovery.prefillIpsPrompt', {
            name: displayedSelectedServer.name,
            ips: [missingIps.public_ipv4, missingIps.public_ipv6].filter(Boolean).join(' / '),
          })}
          action={{
            label: t('nodes.serverDiscovery.prefillIpsButton'),
            onClick: () => onFillNodeIps(missingIps),
            loading: fillingIps,
          }}
        />
      ) : null}
    </>
  );

  return (
    <div
      data-testid={`${idPrefix}-server-discovery`}
      className={cn(
        'flex flex-col gap-3',
        isEmbedded ? 'p-3.5' : 'rounded-md border border-line-hairline bg-surface p-3.5',
      )}
    >
      <div
        className={cn('flex items-center justify-between gap-2', isEmbedded ? 'flex-nowrap' : 'flex-wrap')}
      >
        <div
          className={cn(
            'flex min-w-0 items-center gap-2',
            isEmbedded ? 'flex-1 overflow-hidden' : 'flex-wrap',
          )}
        >
          {headerLeft ?? (
            <>
              <span className="type-header text-fg-muted">{t('nodes.serverDiscovery.sectionTitle')}</span>
              {providerCaption ? (
                <span translate="no" className="type-mono-sm text-fg-muted">
                  {providerCaption}
                </span>
              ) : null}
            </>
          )}
          {enableIpMatch && matchedByIp && selectedServer?.id !== matchedByIp.id ? (
            <StatusBadge tone="ok" size="sm" label={t('nodes.serverDiscovery.matchedTag')} />
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {enableIpMatch && hasNodeIp && (!hasRequested || (servers.length > 0 && !allServersBound)) ? (
            isEmbedded ? (
              <button
                type="button"
                onClick={() => void handleFindByIp()}
                className="rounded-sm px-1.5 py-0.5 text-[0.75rem] font-medium text-accent-signal transition-colors hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
              >
                {t('nodes.serverDiscovery.findByIp')}
              </button>
            ) : (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                className="whitespace-nowrap"
                onClick={() => void handleFindByIp()}
              >
                {t('nodes.serverDiscovery.findByIp')}
              </Button>
            )
          ) : null}
          {isEmbedded ? (
            <button
              type="button"
              aria-label={t('nodes.serverDiscovery.refresh')}
              title={t('nodes.serverDiscovery.refresh')}
              disabled={refreshing}
              onClick={handleRefresh}
              className="inline-flex items-center justify-center rounded-sm p-1 text-fg-secondary transition-colors hover:bg-elevated-hover hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring disabled:opacity-50"
            >
              <Refresh size={13} className={refreshing ? 'animate-spin' : undefined} />
            </button>
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="whitespace-nowrap"
              leftIcon={<Refresh size={13} />}
              loading={refreshing}
              onClick={handleRefresh}
            >
              {t('nodes.serverDiscovery.refresh')}
            </Button>
          )}
          {headerTrailingAction}
        </div>
      </div>

      {!isLazy && loading && servers.length === 0 ? (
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

      {hasRequested && !loading && !error && servers.length === 0 ? (
        <p className="type-meta text-fg-muted">{t('nodes.serverDiscovery.empty')}</p>
      ) : null}

      {servers.length > 0 || (isLazy && (!hasRequested || loading)) ? (
        <div className="flex flex-col gap-2.5">
          <div
            className={cn(
              'grid grid-cols-1 gap-3',
              inlineOption ? 'sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)] sm:items-start' : '',
            )}
          >
            <div className="flex min-w-0 flex-col gap-1.5">
              <label htmlFor={selectId} className="type-table text-fg">
                {t('nodes.serverDiscovery.pickerLabel')}
              </label>
              {serverCombobox}
            </div>

            {inlineOption ? <div className="min-w-0">{inlineOption}</div> : null}
          </div>

          {displayedSelectedServer ? (
            <div
              data-testid={`${idPrefix}-selected-server-summary`}
              className="flex flex-col gap-2 rounded-md border border-line-hairline bg-elevated/45 px-3 py-2"
            >
              <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
                <div className="flex min-w-0 items-center gap-2">
                  <StatusBadge
                    tone={getCloudVmStatusTone(displayedSelectedServer.status)}
                    size="sm"
                    label={displayedSelectedServer.status || 'unknown'}
                    className="shrink-0"
                  />
                  <span translate="no" className="type-mono-sm truncate font-medium text-fg">
                    {displayedSelectedServer.name}
                  </span>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  {displayedSelectedServer.datacenter || displayedSelectedServer.location ? (
                    <span
                      translate="no"
                      className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-secondary"
                    >
                      {displayedSelectedServer.datacenter || displayedSelectedServer.location}
                    </span>
                  ) : null}
                  {displayedSelectedServer.server_type ? (
                    <span
                      translate="no"
                      className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-secondary"
                    >
                      {displayedSelectedServer.server_type}
                    </span>
                  ) : null}
                  <span
                    translate="no"
                    className="type-mono-sm rounded-sm bg-surface/80 px-1.5 py-0.5 text-fg-muted"
                  >
                    #{displayedSelectedServer.id}
                  </span>
                </div>
              </div>
              {displayedSelectedServer.public_ipv4 || displayedSelectedServer.public_ipv6 ? (
                <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line-hairline pt-1.5">
                  {displayedSelectedServer.public_ipv4 ? (
                    <span className="inline-flex items-center gap-1.5 text-[0.75rem]">
                      <span className="font-medium text-fg-muted">IPv4</span>
                      <span translate="no" className="type-mono-sm text-fg-secondary">
                        {displayedSelectedServer.public_ipv4}
                      </span>
                    </span>
                  ) : null}
                  {displayedSelectedServer.public_ipv6 ? (
                    <span className="inline-flex items-center gap-1.5 text-[0.75rem]">
                      <span className="font-medium text-fg-muted">IPv6</span>
                      <span translate="no" className="type-mono-sm text-fg-secondary">
                        {displayedSelectedServer.public_ipv6}
                      </span>
                    </span>
                  ) : null}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : inlineOption ? (
        <div>{inlineOption}</div>
      ) : null}

      {serverAlerts}

      {children ? <div className="flex flex-col gap-2.5">{children}</div> : null}
    </div>
  );
}
