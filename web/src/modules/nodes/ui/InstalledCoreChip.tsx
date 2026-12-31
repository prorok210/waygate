import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { CoreIcon, Pill, PillLabel, getCoreBorderTintClass, getCoreDisplayName } from '@/common/ui';
import { useI18n } from '@/i18n';

export function InstalledCoreChip({ core }: { core: Schemas['InstalledCoreInfoDTO'] }) {
  const { t } = useI18n();
  const displayName = getCoreDisplayName(core.type);
  const label = core.available
    ? core.version
      ? t('nodes.installedCores.installedWithVersion', { core: displayName, version: core.version })
      : t('nodes.installedCores.installed', { core: displayName })
    : t('nodes.installedCores.notInstalled', { core: displayName });

  return (
    <Pill
      size="md"
      data-testid={`probe-core-chip-${core.type}`}
      icon={<CoreIcon coreType={core.type} size={12} colored={false} />}
      className={cn(
        'mono',
        core.available ? getCoreBorderTintClass(core.type) : 'border-line-hairline bg-input text-fg-muted',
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
