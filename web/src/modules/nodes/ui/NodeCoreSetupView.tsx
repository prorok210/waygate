import { Link } from '@tanstack/react-router';
import type { InstalledCoreInfoDTO, NodeDTO } from '@/api/types';
import { Button, CoreHaproxy, CoreSingbox, CoreXray, Download, Pill, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeCoreSetupViewProps {
  node: NodeDTO;
  activatingCore?: string | null;
  onActivateCore?: (coreType: 'xray' | 'haproxy' | 'singbox') => void;
  installActive?: boolean;
  onOpenXrayInstall?: () => void;
  onOpenSingboxInstall?: () => void;
}

function resolveInstallInfo(
  node: NodeDTO,
  coreType: 'xray' | 'haproxy' | 'singbox',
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
  activatingCore = null,
  installActive = false,
  onOpenXrayInstall,
  onOpenSingboxInstall,
}: NodeCoreSetupViewProps) {
  const { t } = useI18n();
  const anyActivating = activatingCore !== null;

  const cards = [
    {
      type: 'xray' as const,
      title: t('nodes.coreSetup.xrayTitle'),
      summary: t('nodes.coreSetup.xraySummary'),
      configureLabel: t('nodes.coreSetup.configureXray'),
      caps: [
        t('nodes.coreSetup.xrayCaps.clientIngress'),
        t('nodes.coreSetup.xrayCaps.multiHop'),
        t('nodes.coreSetup.xrayCaps.reality'),
        t('nodes.coreSetup.xrayCaps.userStats'),
      ],
    },
    {
      type: 'singbox' as const,
      title: t('nodes.coreSetup.singboxTitle'),
      summary: t('nodes.coreSetup.singboxSummary'),
      configureLabel: t('nodes.coreSetup.configureSingbox'),
      caps: [
        t('nodes.coreSetup.singboxCaps.multiprotocol'),
        t('nodes.coreSetup.singboxCaps.multiHop'),
        t('nodes.coreSetup.singboxCaps.gracefulReload'),
        t('nodes.coreSetup.singboxCaps.userStats'),
      ],
    },
    {
      type: 'haproxy' as const,
      title: t('nodes.coreSetup.haproxyTitle'),
      summary: t('nodes.coreSetup.haproxySummary'),
      configureLabel: t('nodes.coreSetup.configureHaproxy'),
      caps: [
        t('nodes.coreSetup.haproxyCaps.l4Passthrough'),
        t('nodes.coreSetup.haproxyCaps.sniRouting'),
        t('nodes.coreSetup.haproxyCaps.systemPackage'),
      ],
    },
  ];

  return (
    <section
      data-testid="node-core-setup-view"
      aria-labelledby="core-setup-heading"
      className="flex flex-col gap-5"
    >
      <div className="flex flex-col gap-1">
        <h2 id="core-setup-heading" className="type-title text-fg">
          {t('nodes.coreSetup.title')}
        </h2>
        <p className="type-meta max-w-2xl text-fg-secondary">{t('nodes.coreSetup.subtitle')}</p>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {cards.map((card) => {
          const info = resolveInstallInfo(node, card.type);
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

          const isPrimaryConfigure = card.type === 'haproxy' || info.state === 'installed';
          const onInstall =
            card.type === 'xray'
              ? onOpenXrayInstall
              : card.type === 'singbox'
                ? onOpenSingboxInstall
                : undefined;

          return (
            <div
              key={card.type}
              data-testid={`core-setup-card-${card.type}`}
              className="waygate-card flex flex-col justify-between gap-5 rounded-lg border border-line-hairline bg-surface p-5"
            >
              <div className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2.5">
                    <span
                      className={
                        card.type === 'xray'
                          ? 'text-series-teal'
                          : card.type === 'singbox'
                            ? 'text-series-violet'
                            : 'text-series-orchid'
                      }
                    >
                      {card.type === 'xray' ? (
                        <CoreXray size={22} />
                      ) : card.type === 'singbox' ? (
                        <CoreSingbox size={22} />
                      ) : (
                        <CoreHaproxy size={22} />
                      )}
                    </span>
                    <h3 className="type-heading text-fg">{card.title}</h3>
                  </div>

                  <StatusBadge tone={badgeTone} label={badgeLabel} size="sm" />
                </div>

                <p className="type-meta leading-relaxed text-fg-secondary">{card.summary}</p>

                <div className="flex flex-wrap gap-1.5 pt-0.5">
                  {card.caps.map((cap) => (
                    <Pill key={cap} size="xs" className="border-line-hairline bg-input text-fg-secondary">
                      {cap}
                    </Pill>
                  ))}
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-2.5 pt-1">
                {onInstall ? (
                  <Button
                    variant={info.state === 'not_installed' ? 'primary' : 'secondary'}
                    size="md"
                    leftIcon={<Download size={14} />}
                    data-testid={
                      card.type === 'singbox' ? 'open-singbox-install-btn' : 'open-xray-install-btn'
                    }
                    disabled={anyActivating || installActive || !node.enabled}
                    onClick={onInstall}
                  >
                    {card.type === 'singbox'
                      ? info.state === 'installed'
                        ? t('nodes.coreInstall.upgradeReinstallSingbox')
                        : t('nodes.coreInstall.installSingbox')
                      : info.state === 'installed'
                        ? t('nodes.coreInstall.upgradeReinstallXray')
                        : t('nodes.coreInstall.installXray')}
                  </Button>
                ) : null}

                <Link
                  to="/nodes/$id/core/edit"
                  params={{ id: String(node.id) }}
                  search={{ driver: card.type }}
                  data-testid={`activate-core-${card.type}`}
                  className={
                    isPrimaryConfigure
                      ? 'inline-flex h-9 items-center gap-1.5 rounded-md bg-accent-action px-4 text-[0.8125rem] font-medium text-btn-primary-text transition-colors hover:bg-accent-action-hover focus-visible:outline-2 focus-visible:outline-focus-ring'
                      : 'inline-flex h-9 items-center gap-1.5 rounded-md border border-line-rim bg-elevated px-4 text-[0.8125rem] font-medium text-fg transition-colors hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-focus-ring'
                  }
                >
                  <span>{card.configureLabel}</span>
                  <span aria-hidden="true">→</span>
                </Link>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
