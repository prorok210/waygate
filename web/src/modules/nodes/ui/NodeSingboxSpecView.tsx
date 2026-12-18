import { useMemo } from 'react';
import type { ChainDTO, NodeConfigSnapshotDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Pill } from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveSingboxGlobalValues } from '../model/singboxModel';
import { getProtocolToneClass } from '../model/transportTone';
import { CopyableSpecValue, SpecCard, SpecRow } from './NodeCoreReadOnlyParts';
import { NodeSingboxInboundsSpecCard } from './NodeSingboxInboundsSpecCard';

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
  const globals = useMemo(() => resolveSingboxGlobalValues(coreConfig), [coreConfig]);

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
            <SpecRow label={t('nodes.coreSetup.singboxCaps.userStats')}>
              <span translate="no" className="type-mono-sm text-fg">
                127.0.0.1:10085 · 127.0.0.1:9090
              </span>
            </SpecRow>
          </dl>
        </SpecCard>
      </div>
    </div>
  );
}
