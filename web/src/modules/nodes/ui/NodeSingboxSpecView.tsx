import { useMemo } from 'react';
import type { ChainDTO, NodeConfigSnapshotDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveSingboxTelemetrySupport } from '../model/coreInstall';
import { resolveSingboxGlobalValues } from '../model/singboxModel';
import { getProtocolToneClass } from '../model/transportTone';
import { CopyableSpecValue, SpecCard, SpecRow } from './NodeCoreReadOnlyParts';
import { NodeSingboxInboundsSpecCard } from './NodeSingboxInboundsSpecCard';
import { NodeTransitInboundsSpecCard } from './NodeTransitInboundsSpecCard';

function truncateMiddle(value: string, head = 16, tail = 6): string {
  if (value.length <= head + tail + 1) return value;
  return `${value.slice(0, head)}…${value.slice(-tail)}`;
}

export interface NodeSingboxSpecViewProps {
  node: NodeDTO;
  snapshot?: NodeConfigSnapshotDTO;
  chains?: readonly ChainDTO[];
  nodes?: readonly NodeDTO[];
}

export function NodeSingboxSpecView({ node, snapshot, chains = [], nodes = [] }: NodeSingboxSpecViewProps) {
  const { t } = useI18n();
  const coreConfig = useMemo(
    () => snapshot?.core_config ?? node.core_config ?? {},
    [node.core_config, snapshot?.core_config],
  );
  const globals = useMemo(() => resolveSingboxGlobalValues(coreConfig, node), [coreConfig, node]);
  const telemetry = useMemo(() => resolveSingboxTelemetrySupport(node), [node]);
  const missingBothBuildTags = telemetry.tagsKnown && !telemetry.v2rayApi && !telemetry.clashApi;
  const statsEndpoints =
    telemetry.statsMode === 'unavailable'
      ? []
      : [
          telemetry.statsMode === 'v2ray_api' || telemetry.v2rayApi ? '127.0.0.1:10085' : null,
          telemetry.statsMode === 'clash_api' || telemetry.clashApi ? '127.0.0.1:9090' : null,
        ].filter((ep): ep is string => ep !== null);
  const statsModeLabel =
    telemetry.statsMode === 'v2ray_api'
      ? t('nodes.coreTab.singboxStatsModeV2Ray')
      : telemetry.statsMode === 'clash_api'
        ? t('nodes.coreTab.singboxStatsModeClash')
        : t('nodes.coreTab.singboxStatsModeUnavailable');
  const statsNote =
    telemetry.statsMode === 'unavailable'
      ? missingBothBuildTags
        ? t('nodes.coreTab.singboxBothDisabledNote')
        : t('nodes.coreTab.singboxStatsDisabledConfigNote')
      : !telemetry.tagsKnown
        ? t('nodes.coreTab.singboxTagsPendingNote')
        : telemetry.statsMode === 'clash_api'
          ? t('nodes.coreTab.singboxClashStatsNote')
          : !telemetry.clashApi
            ? t('nodes.coreTab.singboxClashDisabledNote')
            : null;

  const domainStrategyValue =
    globals.domain_strategy === 'auto' ? t('nodes.coreTab.autoValue') : globals.domain_strategy;
  const sniffingValue = globals.sniff ? t('nodes.coreTab.onValue') : t('nodes.coreTab.offValue');
  const blockPrivateValue =
    globals.block_private_ips === 'true'
      ? t('nodes.coreTab.onValue')
      : globals.block_private_ips === 'false'
        ? t('nodes.coreTab.offValue')
        : t('cores.xrayForm.modeAutoExit');

  return (
    <div data-testid="node-singbox-spec-view" className="flex flex-col gap-4">
      <NodeSingboxInboundsSpecCard node={node} coreConfig={coreConfig} chains={chains} nodes={nodes} />
      <NodeTransitInboundsSpecCard coreKind="singbox" node={node} coreConfig={coreConfig} chains={chains} />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SpecCard title={t('cores.xrayForm.transitIdentityTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('cores.xrayForm.transitTransport')}>
              <Pill
                size="sm"
                translate="no"
                className={cn('mono border-transparent', getProtocolToneClass(globals.transit_transport))}
              >
                {globals.transit_transport}
              </Pill>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.transitPort')}>
              <span translate="no" className="type-mono-sm text-fg tabular-nums">
                :{globals.transit_port}
              </span>
            </SpecRow>
            {globals.transit_transport === 'ws' ? (
              <SpecRow label={t('cores.singboxForm.transitWsPathLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {globals.transit_ws_path}
                </span>
              </SpecRow>
            ) : null}
            {globals.transit_transport === 'grpc' ? (
              <SpecRow label={t('cores.singboxForm.transitGrpcServiceLabel')}>
                <span translate="no" className="type-mono-sm text-fg">
                  {globals.transit_grpc_service_name}
                </span>
              </SpecRow>
            ) : null}
            <SpecRow label={t('cores.xrayForm.realityMode')}>
              <span className="text-[0.8125rem] text-fg-secondary">
                {globals.reality_mode === 'external'
                  ? t('cores.xrayForm.realityExternal')
                  : t('cores.xrayForm.realitySelfSteal')}
              </span>
            </SpecRow>
            <SpecRow label={t('cores.xrayForm.realitySni')}>
              {globals.reality_sni ? (
                <span translate="no" className="type-mono-sm text-fg">
                  {globals.reality_sni}
                </span>
              ) : (
                <span className="type-meta text-fg-muted">—</span>
              )}
            </SpecRow>
            {globals.reality_mode === 'external' ? (
              <SpecRow label={t('cores.xrayForm.realityDest')}>
                {globals.reality_dest ? (
                  <span translate="no" className="type-mono-sm text-fg">
                    {globals.reality_dest}
                  </span>
                ) : (
                  <span className="type-meta text-fg-muted">—</span>
                )}
              </SpecRow>
            ) : (
              <SpecRow label={t('cores.xrayForm.coverTlsPort')}>
                {globals.cover_tls_port > 0 ? (
                  <span translate="no" className="type-mono-sm text-fg tabular-nums">
                    :{globals.cover_tls_port}
                  </span>
                ) : (
                  <span className="type-meta text-fg-muted">—</span>
                )}
              </SpecRow>
            )}
            <SpecRow label={t('nodes.coreTab.publicKeyLabel')}>
              <CopyableSpecValue
                label={t('nodes.coreTab.publicKeyLabel')}
                value={node.reality_public_key || ''}
                display={node.reality_public_key ? truncateMiddle(node.reality_public_key, 16, 6) : undefined}
              />
            </SpecRow>
          </dl>
        </SpecCard>

        <SpecCard title={t('nodes.coreTab.advancedTuningTitle')}>
          <dl className="flex flex-col">
            <SpecRow label={t('nodes.coreTab.domainStrategyLabel')}>
              <span
                translate={globals.domain_strategy !== 'auto' ? 'no' : undefined}
                className={
                  globals.domain_strategy !== 'auto'
                    ? 'type-mono-sm text-fg'
                    : 'text-[0.8125rem] text-fg-secondary'
                }
              >
                {domainStrategyValue}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.sniffingLabel')}>
              <span className="text-[0.8125rem] text-fg-secondary">{sniffingValue}</span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.blockPrivateLabel')}>
              <span className="text-[0.8125rem] text-fg-secondary">{blockPrivateValue}</span>
            </SpecRow>
            <SpecRow label={t('cores.singboxForm.logLevelLabel')}>
              <span translate="no" className="type-mono-sm text-fg">
                {globals.log_level}
              </span>
            </SpecRow>
            <SpecRow label={t('nodes.coreTab.singboxStatsModeLabel')}>
              <div className="flex flex-col items-end gap-0.5 text-right">
                <div className="flex flex-wrap items-center justify-end gap-1.5">
                  <Pill
                    size="xs"
                    data-testid="singbox-stats-mode-badge"
                    className={cn(
                      'border-transparent',
                      telemetry.statsMode === 'v2ray_api'
                        ? 'bg-ok-tint text-ok'
                        : telemetry.statsMode === 'clash_api'
                          ? 'bg-info-tint text-info'
                          : 'bg-muted-tint text-fg-muted',
                    )}
                  >
                    {statsModeLabel}
                  </Pill>
                </div>
                {statsEndpoints.length > 0 ? (
                  <span translate="no" className="type-mono-sm text-fg">
                    {statsEndpoints.join(' · ')}
                  </span>
                ) : missingBothBuildTags ? (
                  <span className="text-[0.8125rem] text-fg-secondary">
                    {t('nodes.coreTab.singboxStatsUnavailable')}
                  </span>
                ) : null}
                {statsNote ? (
                  <span
                    data-testid="singbox-spec-telemetry-note"
                    className="type-meta max-w-xs text-fg-muted"
                  >
                    {statsNote}
                  </span>
                ) : null}
              </div>
            </SpecRow>
          </dl>
        </SpecCard>
      </div>
    </div>
  );
}
