import { useMemo, useState } from 'react';
import type { Schemas } from '@/api/types';
import { CopyableValue, DataTable, Pill, ProtocolBadge, SecurityBadge } from '@/common/ui';
import type { DataTableColumn } from '@/common/ui';
import { useDataTableLabels, useI18n, type TranslateFn } from '@/i18n';
import { countBoundChainsByInboundTag } from '../model/clientInboundsValidation';
import { parseSingboxClientInbounds, resolveSingboxInboundDisplay } from '../model/singboxModel';
import { ChainLinkPill, SpecCard } from './NodeCoreReadOnlyParts';
import { NodeSingboxInboundDetailDrawer } from './NodeSingboxInboundDetailDrawer';

export interface NodeSingboxInboundsSpecCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
  chains?: readonly Schemas['ChainDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
}

function buildInboundSecurityFlags(ib: Schemas['SingboxInboundConfig'], t: TranslateFn): string[] {
  const flags: string[] = [];
  const secMode = ib.protocol === 'vless' ? (ib.security_mode || 'reality').toLowerCase() : 'tls';
  if (secMode === 'tls' && ib.tls_cert_source === 'managed_acme') {
    flags.push(t('nodes.coreTab.clientInboundsAcmeBadge'));
  }
  if (ib.protocol === 'hysteria2') {
    if (ib.obfs === 'salamander') flags.push('salamander');
    if (ib.masquerade) flags.push('masquerade');
  }
  if (ib.protocol === 'tuic') {
    if (ib.congestion_control) flags.push(ib.congestion_control);
    if (ib.zero_rtt_handshake) flags.push('0-RTT');
  }
  if (ib.protocol === 'anytls' && ib.padding_scheme?.length) {
    flags.push('padding');
  }
  if (ib.cdn_host?.trim()) flags.push(t('nodes.coreTab.clientInboundsCdnBadge'));
  if (ib.accept_proxy_protocol) flags.push(t('nodes.coreTab.clientInboundsProxyV2Badge'));
  if (ib.tls_insecure) flags.push('insecure');
  return flags;
}

export function NodeSingboxInboundsSpecCard({
  node,
  coreConfig,
  chains = [],
  nodes = [],
}: NodeSingboxInboundsSpecCardProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const effectiveConfig = useMemo(() => coreConfig ?? node.core_config ?? {}, [coreConfig, node.core_config]);
  const inbounds = useMemo(() => parseSingboxClientInbounds(effectiveConfig), [effectiveConfig]);
  const boundByTag = useMemo(
    () => countBoundChainsByInboundTag(node.id, chains, nodes.length > 0 ? nodes : [node]),
    [node, chains, nodes],
  );

  if (inbounds.length === 0) {
    return (
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <p data-testid="node-singbox-inbounds-spec-empty" className="type-meta text-fg-muted">
          {t('cores.singboxForm.noInboundsHint')}
        </p>
      </SpecCard>
    );
  }

  const securityLabel = (mode: string) => {
    if (mode === 'tls') return t('cores.xrayForm.securityModeTls');
    if (mode === 'none') return t('cores.xrayForm.securityModeNone');
    return t('cores.xrayForm.securityModeReality');
  };

  const columns: DataTableColumn<Schemas['SingboxInboundConfig']>[] = [
    {
      key: 'inbound',
      header: t('nodes.coreTab.clientInboundsColInbound'),
      className: 'w-[19%]',
      renderCell: (ib) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
              {ib.tag}
            </span>
            {ib.enabled === false ? (
              <Pill size="xs" className="border-transparent bg-muted-tint text-fg-muted">
                {t('nodes.coreTab.clientInboundsDisabledBadge')}
              </Pill>
            ) : null}
          </div>
          {ib.label ? <span className="type-meta truncate text-fg-muted">{ib.label}</span> : null}
        </div>
      ),
    },
    {
      key: 'port',
      header: t('nodes.coreTab.clientInboundsColPort'),
      className: 'w-[11%]',
      renderCell: (ib) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <span translate="no" className="type-mono-sm text-fg tabular-nums">
            :{ib.port}
          </span>
          {ib.protocol === 'hysteria2' && ib.port_hopping ? (
            <span translate="no" className="type-meta truncate font-mono text-fg-muted tabular-nums">
              {ib.port_hopping}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'protocol',
      header: t('cores.singboxForm.protocolLabel'),
      className: 'w-[14%]',
      renderCell: (ib) => (
        <ProtocolBadge
          protocol={ib.protocol}
          suffix={ib.protocol === 'vless' && ib.transport ? ib.transport : undefined}
          size="xs"
        />
      ),
    },
    {
      key: 'security',
      header: t('nodes.coreTab.clientInboundsColSecurity'),
      className: 'w-[21%]',
      renderCell: (ib) => {
        const { secMode } = resolveSingboxInboundDisplay(ib, node);
        const securityFlags = buildInboundSecurityFlags(ib, t);
        return (
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <SecurityBadge mode={secMode} label={securityLabel(secMode)} size="xs" />
            {securityFlags.length > 0 ? (
              <span className="type-meta truncate text-fg-muted">· {securityFlags.join(' · ')}</span>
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
        const { primarySni } = resolveSingboxInboundDisplay(ib, node);
        return <CopyableValue value={primarySni || ''} className="text-fg-secondary" />;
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
    selectedTag !== null ? (inbounds.find((ib) => ib.tag === selectedTag) ?? null) : null;

  return (
    <>
      <SpecCard title={t('nodes.coreTab.clientInboundsTitle')}>
        <div
          data-testid="node-singbox-inbounds-spec-card"
          className="-mx-4 -mb-4 overflow-hidden rounded-b-lg sm:-mx-5 sm:-mb-5"
        >
          <DataTable
            className="rounded-none border-0 shadow-none"
            tableLayout="fixed"
            tableClassName="min-w-[820px]"
            variant="dense"
            columns={columns}
            rows={inbounds}
            getRowKey={(ib) => ib.tag}
            getRowTestId={(ib) => `singbox-spec-inbound-${ib.tag}`}
            onRowClick={(ib) => setSelectedTag(ib.tag)}
            labels={tableLabels}
            renderMobileCard={(ib) => {
              const boundChains = boundByTag.get(ib.tag) ?? [];
              const { secMode, primarySni } = resolveSingboxInboundDisplay(ib, node);
              const securityFlags = buildInboundSecurityFlags(ib, t);
              return (
                <div className="flex flex-col gap-2">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-1.5">
                      <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
                        {ib.tag}
                      </span>
                      <span translate="no" className="type-mono-sm text-fg-secondary tabular-nums">
                        :{ib.port}
                      </span>
                    </div>
                    <ProtocolBadge
                      protocol={ib.protocol}
                      suffix={ib.protocol === 'vless' && ib.transport ? ib.transport : undefined}
                      size="xs"
                    />
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <SecurityBadge mode={secMode} label={securityLabel(secMode)} size="xs" />
                    {securityFlags.length > 0 ? (
                      <span className="type-meta text-fg-muted">· {securityFlags.join(' · ')}</span>
                    ) : null}
                    {primarySni ? (
                      <span translate="no" className="type-mono-sm truncate text-fg-secondary">
                        · {primarySni}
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

      <NodeSingboxInboundDetailDrawer
        open={selectedInbound !== null}
        onOpenChange={(open) => {
          if (!open) setSelectedTag(null);
        }}
        inbound={selectedInbound}
        boundChains={selectedInbound ? (boundByTag.get(selectedInbound.tag) ?? []) : []}
        node={node}
      />
    </>
  );
}
