import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { CopyableValue, DataTable, Pill, ProtocolBadge, SecurityBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, type TranslateFn } from '@/i18n';
import { getNodeClientInbounds } from '@/modules/chains';
import { isDomainHostname, parseXrayClientInbounds } from '../model/clientInboundsModel';
import { countBoundChainsByInboundTag } from '../model/clientInboundsValidation';
import {
  resolveXrayFormValues,
  resolveXraySecurityValues,
  type XrayResolvedConfig,
} from '../model/nodeCoreModel';
import { ChainLinkPill, SpecCard } from './NodeCoreReadOnlyParts';
import { NodeXrayInboundDetailDrawer } from './NodeXrayInboundDetailDrawer';

export interface NodeXrayInboundsSpecCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
}

function buildInboundTableRow(params: {
  ib: Schemas['ClientInboundDescriptor'];
  primaryValues: XrayResolvedConfig;
  namedCfg?: Schemas['XrayClientInboundConfig'];
  node: Schemas['NodeDTO'];
  t: TranslateFn;
}): {
  secMode: string;
  transport: string;
  primarySni: string;
  securityFlags: string[];
} {
  const { ib, primaryValues, namedCfg, node, t } = params;
  const isPrimary = ib.is_default || !ib.tag;
  const secValues = isPrimary
    ? primaryValues
    : resolveXraySecurityValues((namedCfg ?? {}) as unknown as Record<string, unknown>);
  const secMode = isPrimary ? primaryValues.security_mode : ib.security_mode || secValues.security_mode;
  const transport = isPrimary ? primaryValues.client_transport : ib.transport;

  let primarySni = '';
  const cdnHost = (isPrimary ? primaryValues.cdn_host : namedCfg?.cdn_host || ib.cdn_host || '').trim();

  if (secMode === 'reality') {
    primarySni = (isPrimary ? primaryValues.reality_sni : namedCfg?.reality_sni || ib.sni || '').trim();
  } else if (secMode === 'tls') {
    const cdnDomainFallback = isDomainHostname(cdnHost) ? cdnHost : '';
    primarySni =
      (isPrimary ? primaryValues.tls_sni : namedCfg?.tls_sni || ib.sni || '').trim() ||
      node.public_domain?.trim() ||
      cdnDomainFallback;
  } else {
    primarySni = cdnHost || node.public_domain?.trim() || '';
  }

  const securityFlags: string[] = [];
  if (secMode === 'tls') {
    const certSrc = isPrimary
      ? primaryValues.tls_cert_source
      : ib.tls_cert_source || secValues.tls_cert_source;
    if (certSrc === 'managed_acme') {
      securityFlags.push(t('nodes.coreTab.clientInboundsAcmeBadge'));
    }
  }
  if (ib.behind_sni_mux) securityFlags.push(t('nodes.coreTab.clientInboundsSniMuxBadge'));
  if (cdnHost) securityFlags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (transport === 'xhttp' && secValues.xhttp_download.enabled)
    securityFlags.push(t('nodes.coreTab.clientInboundsSplitBadge'));
  const acceptProxy = isPrimary
    ? primaryValues.sockopt_accept_proxy_protocol
    : ib.accept_proxy_protocol === true;
  if (acceptProxy) securityFlags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));

  return { secMode, transport, primarySni, securityFlags };
}

export function NodeXrayInboundsSpecCard({
  node,
  coreConfig,
  chains = [],
  nodes = [],
}: NodeXrayInboundsSpecCardProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const effectiveConfig = useMemo(() => coreConfig ?? node.core_config ?? {}, [coreConfig, node.core_config]);
  const inbounds = useMemo(() => getNodeClientInbounds(node), [node]);
  const primaryValues = useMemo(() => resolveXrayFormValues(node, effectiveConfig), [node, effectiveConfig]);
  const namedConfigByTag = useMemo(() => {
    const map = new Map<string, Schemas['XrayClientInboundConfig']>();
    for (const cfg of parseXrayClientInbounds(effectiveConfig)) {
      if (cfg.tag) map.set(cfg.tag, cfg);
    }
    return map;
  }, [effectiveConfig]);
  const boundByTag = useMemo(
    () => countBoundChainsByInboundTag(node.id, chains, nodes.length > 0 ? nodes : [node]),
    [node, chains, nodes],
  );

  if (inbounds.length === 0) {
    return (
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <p data-testid="node-xray-inbounds-spec-empty" className="type-meta text-fg-muted">
          {t('cores.xrayForm.inboundsNoneEnabledHint')}
        </p>
      </SpecCard>
    );
  }

  const securityLabel = (mode: string) => {
    if (mode === 'tls') return t('cores.xrayForm.securityModeTls');
    if (mode === 'none') return t('cores.xrayForm.securityModeNone');
    return t('cores.xrayForm.securityModeReality');
  };

  const getRowId = (ib: Schemas['ClientInboundDescriptor']) =>
    ib.is_default || !ib.tag ? '__primary__' : ib.tag;

  const columns: DataTableColumn<Schemas['ClientInboundDescriptor']>[] = [
    {
      key: 'inbound',
      header: t('nodes.coreTab.clientInboundsColInbound'),
      className: 'w-[19%]',
      renderCell: (ib) => {
        const displayTag = ib.is_default || !ib.tag ? 'default' : ib.tag;
        return (
          <div className="flex min-w-0 flex-col gap-0.5">
            <div className="flex flex-wrap items-center gap-1.5">
              <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                {displayTag}
              </span>
              {ib.is_default ? (
                <Pill size="xs" className="border-transparent bg-elevated-hover text-fg-secondary">
                  {t('nodes.coreTab.clientInboundsPrimaryBadge')}
                </Pill>
              ) : null}
              {!ib.enabled ? (
                <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
                  {t('nodes.coreTab.clientInboundsDisabledBadge')}
                </Pill>
              ) : null}
            </div>
            {ib.label ? <span className="type-meta truncate text-fg-muted">{ib.label}</span> : null}
          </div>
        );
      },
    },
    {
      key: 'port',
      header: t('nodes.coreTab.clientInboundsColPort'),
      className: 'w-[11%]',
      renderCell: (ib) => (
        <span translate="no" className="type-mono-sm text-fg tabular-nums">
          :{ib.listen_port}
        </span>
      ),
    },
    {
      key: 'transport',
      header: t('nodes.coreTab.clientInboundsColTransport'),
      className: 'w-[14%]',
      renderCell: (ib) => {
        const row = buildInboundTableRow({
          ib,
          primaryValues,
          namedCfg: ib.tag ? namedConfigByTag.get(ib.tag) : undefined,
          node,
          t,
        });
        return <ProtocolBadge protocol={row.transport} size="xs" />;
      },
    },
    {
      key: 'security',
      header: t('nodes.coreTab.clientInboundsColSecurity'),
      className: 'w-[21%]',
      renderCell: (ib) => {
        const row = buildInboundTableRow({
          ib,
          primaryValues,
          namedCfg: ib.tag ? namedConfigByTag.get(ib.tag) : undefined,
          node,
          t,
        });
        return (
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <SecurityBadge mode={row.secMode} label={securityLabel(row.secMode)} size="xs" />
            {row.securityFlags.length > 0 ? (
              <span className="type-meta truncate text-fg-muted">· {row.securityFlags.join(' · ')}</span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'sni',
      header: t('nodes.coreTab.clientInboundsColSni'),
      className: 'w-[17%]',
      renderCell: (ib) => {
        const row = buildInboundTableRow({
          ib,
          primaryValues,
          namedCfg: ib.tag ? namedConfigByTag.get(ib.tag) : undefined,
          node,
          t,
        });
        return <CopyableValue value={row.primarySni || ''} className="text-fg-secondary" />;
      },
    },
    {
      key: 'chains',
      header: t('nodes.coreTab.clientInboundsChainsLabel'),
      align: 'right',
      className: 'w-[18%]',
      renderCell: (ib) => {
        const boundChains = boundByTag.get(ib.tag) ?? [];
        return (
          <div className="flex flex-wrap items-center justify-end gap-1.5">
            {boundChains.length === 0 ? (
              <span className="type-meta text-fg-muted">{t('nodes.coreTab.clientInboundsUnbound')}</span>
            ) : (
              boundChains.map((chain) => <ChainLinkPill key={chain.id} chain={chain} />)
            )}
          </div>
        );
      },
    },
  ];

  const selectedInbound =
    selectedTag !== null ? (inbounds.find((ib) => getRowId(ib) === selectedTag) ?? null) : null;

  return (
    <>
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <div
          data-testid="node-xray-inbounds-spec-card"
          className="-mx-4 -mb-4 overflow-hidden rounded-b-lg sm:-mx-5 sm:-mb-5"
        >
          <DataTable
            className="rounded-none border-0 shadow-none"
            tableLayout="fixed"
            tableClassName="min-w-[820px]"
            variant="dense"
            columns={columns}
            rows={inbounds}
            getRowKey={getRowId}
            getRowTestId={(ib) => `node-spec-inbound-${ib.tag || 'primary'}`}
            onRowClick={(ib) => setSelectedTag(getRowId(ib))}
            labels={tableLabels}
            renderMobileCard={(ib) => {
              const boundChains = boundByTag.get(ib.tag) ?? [];
              const displayTag = ib.is_default || !ib.tag ? 'default' : ib.tag;
              const row = buildInboundTableRow({
                ib,
                primaryValues,
                namedCfg: ib.tag ? namedConfigByTag.get(ib.tag) : undefined,
                node,
                t,
              });
              return (
                <div className="flex flex-col gap-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-1.5">
                      <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                        {displayTag}
                      </span>
                      <span translate="no" className="type-mono-sm text-fg-secondary tabular-nums">
                        :{ib.listen_port}
                      </span>
                    </div>
                    <ProtocolBadge protocol={row.transport} size="xs" />
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <SecurityBadge mode={row.secMode} label={securityLabel(row.secMode)} size="xs" />
                    {row.securityFlags.length > 0 ? (
                      <span className="type-meta text-fg-muted">· {row.securityFlags.join(' · ')}</span>
                    ) : null}
                    {row.primarySni ? (
                      <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                        · {row.primarySni}
                      </span>
                    ) : null}
                  </div>
                  {boundChains.length > 0 ? (
                    <div className="flex flex-wrap items-center gap-1.5">
                      {boundChains.map((chain) => (
                        <ChainLinkPill key={chain.id} chain={chain} />
                      ))}
                    </div>
                  ) : null}
                </div>
              );
            }}
          />
        </div>
      </SpecCard>

      <NodeXrayInboundDetailDrawer
        open={selectedInbound !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedTag(null);
        }}
        inbound={selectedInbound}
        primaryValues={primaryValues}
        namedCfg={selectedInbound?.tag ? namedConfigByTag.get(selectedInbound.tag) : undefined}
        boundChains={selectedInbound ? (boundByTag.get(selectedInbound.tag) ?? []) : []}
        node={node}
        nodes={nodes}
      />
    </>
  );
}
