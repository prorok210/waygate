import type { InstalledCoreInfoDTO, NodeDTO } from '@/api/types';
import { Button, CoreHaproxy, CoreXray, Download, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeCoreSetupViewProps {
  node: NodeDTO;
  activatingCore: string | null;
  onActivateCore: (coreType: 'xray' | 'haproxy') => void;
  installActive?: boolean;
  onOpenXrayInstall?: () => void;
}

interface CoreCardSpec {
  type: 'xray' | 'haproxy';
  titleKey: 'nodes.coreSetup.xrayTitle' | 'nodes.coreSetup.haproxyTitle';
  summaryKey: 'nodes.coreSetup.xraySummary' | 'nodes.coreSetup.haproxySummary';
}

const CORE_CARDS: ReadonlyArray<CoreCardSpec> = [
  {
    type: 'xray',
    titleKey: 'nodes.coreSetup.xrayTitle',
    summaryKey: 'nodes.coreSetup.xraySummary',
  },
  {
    type: 'haproxy',
    titleKey: 'nodes.coreSetup.haproxyTitle',
    summaryKey: 'nodes.coreSetup.haproxySummary',
  },
];

function resolveInstallInfo(
  node: NodeDTO,
  coreType: 'xray' | 'haproxy',
): { state: 'installed' | 'not_installed' | 'unknown'; entry?: InstalledCoreInfoDTO } {
  if (!Array.isArray(node.installed_cores)) {
    return { state: 'unknown' };
  }
  const match = node.installed_cores.find((c) => c.type.trim().toLowerCase() === coreType);
  if (match) {
    return { state: match.available ? 'installed' : 'not_installed', entry: match };
  }
  if (node.installed_cores.length > 0 || node.last_seen_at !== null) {
    return { state: 'not_installed' };
  }
  return { state: 'unknown' };
}

export function NodeCoreSetupView({
  node,
  activatingCore,
  onActivateCore,
  installActive = false,
  onOpenXrayInstall,
}: NodeCoreSetupViewProps) {
  const { t } = useI18n();
  const anyActivating = activatingCore !== null;

  return (
    <section
      data-testid="node-core-setup-view"
      aria-labelledby="core-setup-heading"
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-6"
    >
      <div className="flex flex-col gap-1">
        <h2 id="core-setup-heading" className="type-title text-fg">
          {t('nodes.coreSetup.title')}
        </h2>
        <p className="type-meta max-w-2xl text-fg-secondary">{t('nodes.coreSetup.subtitle')}</p>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {CORE_CARDS.map((card) => {
          const info = resolveInstallInfo(node, card.type);
          const isActivatingThis = activatingCore === card.type;

          const badgeTone =
            info.state === 'installed' ? 'ok' : info.state === 'not_installed' ? 'warn' : 'muted';
          const badgeLabel =
            info.state === 'installed'
              ? info.entry?.version
                ? t('nodes.coreSetup.installedBadge', { version: info.entry.version })
                : t('nodes.coreSetup.installedNoVersion')
              : info.state === 'not_installed'
                ? t('nodes.coreSetup.notInstalledBadge')
                : t('nodes.coreSetup.unknownBadge');

          return (
            <div
              key={card.type}
              data-testid={`core-setup-card-${card.type}`}
              className="flex flex-col justify-between gap-4 rounded-lg border border-line-hairline bg-elevated p-5"
            >
              <div className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2.5">
                    <span className={card.type === 'xray' ? 'text-series-teal' : 'text-series-orchid'}>
                      {card.type === 'xray' ? <CoreXray size={22} /> : <CoreHaproxy size={22} />}
                    </span>
                    <h3 className="type-table text-[0.9375rem] font-semibold text-fg">{t(card.titleKey)}</h3>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    <StatusBadge tone={badgeTone} label={badgeLabel} size="sm" />
                    {card.type === 'xray' && info.entry?.managed ? (
                      <span data-testid="setup-xray-managed-badge">
                        <StatusBadge tone="info" size="sm" label={t('nodes.coreInstall.managedByAgent')} />
                      </span>
                    ) : null}
                  </div>
                </div>

                <p className="type-meta leading-relaxed text-fg-secondary">{t(card.summaryKey)}</p>

                {card.type === 'haproxy' ? (
                  <div data-testid="haproxy-system-package-badge" className="flex items-center">
                    <StatusBadge tone="muted" size="sm" label={t('nodes.coreInstall.haproxySystemPackage')} />
                  </div>
                ) : null}

                {info.state === 'not_installed' ? (
                  <p className="type-meta rounded-md border border-warn/35 bg-warn-tint/35 px-3 py-2 text-warn">
                    {t('nodes.coreSetup.notInstalledHint')}
                  </p>
                ) : null}
              </div>

              <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
                {card.type === 'xray' && onOpenXrayInstall ? (
                  <Button
                    variant={info.state === 'not_installed' ? 'primary' : 'secondary'}
                    size="md"
                    leftIcon={<Download size={15} />}
                    data-testid="open-xray-install-btn"
                    disabled={anyActivating || installActive || !node.enabled}
                    onClick={onOpenXrayInstall}
                  >
                    {info.state === 'installed'
                      ? t('nodes.coreInstall.upgradeReinstallXray')
                      : t('nodes.coreInstall.installXray')}
                  </Button>
                ) : null}
                <Button
                  variant={info.state === 'not_installed' ? 'secondary' : 'primary'}
                  size="md"
                  data-testid={`activate-core-${card.type}`}
                  loading={isActivatingThis}
                  disabled={anyActivating || (card.type === 'xray' && installActive)}
                  onClick={() => onActivateCore(card.type)}
                >
                  {isActivatingThis
                    ? t('nodes.coreSetup.activating')
                    : t('nodes.coreSetup.activateAndConfigure')}
                </Button>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
