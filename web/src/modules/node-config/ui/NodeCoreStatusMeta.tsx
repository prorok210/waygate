import type { Schemas } from '@/api/types';
import { CoreIcon, Pill, StatusBadge } from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';
import { getNodeCoreStatus, resolveActiveCoreVersion } from '@/modules/nodes';

export interface NodeCoreStatusMetaProps {
  node: Schemas['NodeDTO'];
  xrayStatus: Schemas['NodeDetailDTO']['xray_status'];
  snapshot?: Schemas['NodeConfigSnapshotDTO'];
  asHeading?: boolean;
}

export function NodeCoreStatusMeta({
  node,
  xrayStatus,
  snapshot,
  asHeading = false,
}: NodeCoreStatusMetaProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();

  const coreStatus = getNodeCoreStatus(node, xrayStatus.xray_up);
  const currentCoreType = coreStatus.coreType;
  const coreVersion = resolveActiveCoreVersion(node, xrayStatus.last_xray_version);

  const coreName =
    currentCoreType === 'xray'
      ? t('nodes.coreStatus.xrayShort')
      : currentCoreType === 'haproxy'
        ? t('nodes.coreStatus.haproxyShort')
        : currentCoreType === 'singbox'
          ? t('nodes.coreStatus.singboxShort')
          : currentCoreType;

  const coreStateLabel = !node.enabled
    ? t('nodes.agentStatus.disabled')
    : coreStatus.running
      ? t('nodes.coreStatus.running')
      : t('nodes.coreStatus.down');

  const coreStateTone = !node.enabled
    ? 'muted'
    : coreStatus.running
      ? 'ok'
      : coreStatus.tone === 'warn'
        ? 'warn'
        : 'crit';

  const configMode = snapshot?.config_mode ?? node.config_mode ?? 'managed';
  const showNonManagedModePill = configMode === 'raw' || configMode === 'template';
  const nonManagedModeLabel =
    configMode === 'raw' ? t('nodes.coreTab.rawModeMeta') : t('nodes.coreTab.templateModeMeta');

  const syncHash = (snapshot?.rendered_hash || node.last_config_hash || '').slice(0, 8);
  const syncVariant = snapshot ? (snapshot.in_sync ? 'in_sync' : 'drifted') : 'in_sync';

  return (
    <div
      data-testid="core-runtime-card"
      aria-label={coreName}
      className="flex flex-wrap items-center gap-2.5"
    >
      <span className="inline-flex items-baseline gap-2">
        <span className="inline-flex shrink-0 self-center">
          <CoreIcon coreType={currentCoreType} size={asHeading ? 22 : 18} />
        </span>
        {asHeading ? (
          <h1 className="type-display text-fg">{coreName}</h1>
        ) : (
          <span className="type-heading text-fg">{coreName}</span>
        )}
        {coreVersion ? (
          <span translate="no" className="type-mono-sm text-fg-secondary">
            {coreVersion}
          </span>
        ) : null}
      </span>
      <StatusBadge tone={coreStateTone} size="sm" label={coreStateLabel} />
      {snapshot || syncHash ? (
        <span
          title={syncHash ? t('nodes.coreTab.configHashTooltip', { hash: syncHash }) : undefined}
          className="inline-flex"
        >
          <StatusBadge variant={syncVariant} size="sm" label={statusLabel(syncVariant)} />
        </span>
      ) : null}
      {showNonManagedModePill ? (
        <Pill size="sm" className="border-line-hairline bg-input text-fg-secondary">
          {nonManagedModeLabel}
        </Pill>
      ) : null}
    </div>
  );
}
