import type { InstalledCoreInfoDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { CoreHaproxy, CoreSingbox, CoreXray, Pill, PillLabel } from '@/common/ui';
import { useI18n } from '@/i18n';

function formatCoreChipName(coreType: string): string {
  if (coreType === 'xray') return 'Xray';
  if (coreType === 'haproxy') return 'HAProxy';
  if (coreType === 'singbox') return 'sing-box';
  return coreType;
}

export function InstalledCoreChip({ core }: { core: InstalledCoreInfoDTO }) {
  const { t } = useI18n();
  const displayName = formatCoreChipName(core.type);
  const label = core.available
    ? core.version
      ? t('nodes.installedCores.installedWithVersion', { core: displayName, version: core.version })
      : t('nodes.installedCores.installed', { core: displayName })
    : t('nodes.installedCores.notInstalled', { core: displayName });

  return (
    <Pill
      size="md"
      data-testid={`probe-core-chip-${core.type}`}
      icon={
        core.type === 'haproxy' ? (
          <CoreHaproxy size={12} />
        ) : core.type === 'singbox' ? (
          <CoreSingbox size={12} />
        ) : (
          <CoreXray size={12} />
        )
      }
      className={cn(
        'mono',
        core.available
          ? core.type === 'haproxy'
            ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
            : core.type === 'singbox'
              ? 'border-series-violet/35 bg-violet-tint text-series-violet'
              : 'border-series-teal/35 bg-teal-tint text-series-teal'
          : 'border-line-hairline bg-input text-fg-muted',
      )}
    >
      <PillLabel>{label}</PillLabel>
      {core.managed ? (
        <span className="rounded-sm bg-elevated px-1 text-[0.6875rem] text-fg-secondary">
          {t('nodes.installedCores.managedTag')}
        </span>
      ) : null}
    </Pill>
  );
}
