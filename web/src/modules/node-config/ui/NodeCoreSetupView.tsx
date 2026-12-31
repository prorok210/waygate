import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  Button,
  Copy,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  Download,
  Pill,
  Refresh,
  StatusBadge,
  getButtonClassName,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { resolveInstalledCoreInfo, resolveSingboxTelemetrySupport } from '@/modules/nodes';
import { CORE_QUICK_PRESETS } from '../model/coreQuickPresets';

export interface NodeCoreSetupViewProps {
  node: Schemas['NodeDTO'];
  activatingCore?: string | null;
  onActivateCore?: (coreType: 'xray' | 'haproxy' | 'singbox') => void;
  installActive?: boolean;
  onOpenXrayInstall?: () => void;
  onOpenSingboxInstall?: () => void;
  onRefreshNode?: () => void;
  refreshingNode?: boolean;
  hideHeading?: boolean;
  canMutate?: boolean;
}

export function NodeCoreSetupView({
  node,
  activatingCore = null,
  installActive = false,
  onOpenXrayInstall,
  onOpenSingboxInstall,
  onRefreshNode,
  refreshingNode = false,
  hideHeading = false,
  canMutate = true,
}: NodeCoreSetupViewProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const anyActivating = activatingCore !== null;
  const haproxyCommand = t('nodes.coreSetup.haproxyInstallCommand');

  const handleCopyCommand = () => {
    void navigator.clipboard
      ?.writeText(haproxyCommand)
      .then(() => toast({ severity: 'success', title: t('nodes.coreSetup.commandCopied') }))
      .catch(() => {});
  };

  const singboxTelemetry = resolveSingboxTelemetrySupport(node);
  const singboxStatsCap =
    singboxTelemetry.statsMode === 'v2ray_api'
      ? t('nodes.coreSetup.singboxCaps.userStats')
      : singboxTelemetry.statsMode === 'clash_api'
        ? t('nodes.coreSetup.singboxCaps.userStatsClashApi')
        : null;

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
        ...(singboxStatsCap ? [singboxStatsCap] : []),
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
      aria-label={hideHeading ? t('nodes.coreSetup.title') : undefined}
      aria-labelledby={hideHeading ? undefined : 'core-setup-heading'}
      className="flex flex-col gap-5"
    >
      {!hideHeading ? (
        <div className="flex flex-col gap-1">
          <h2 id="core-setup-heading" className="type-display text-fg">
            {t('nodes.coreSetup.title')}
          </h2>
          <p className="type-meta max-w-2xl text-fg-secondary">{t('nodes.coreSetup.subtitle')}</p>
        </div>
      ) : null}

      {canMutate ? (
        <section
          aria-label={t('nodes.coreSetup.presets.title')}
          data-testid="core-quick-presets"
          className="waygate-card flex flex-col gap-2.5 rounded-lg border border-line-hairline bg-surface px-4 py-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between"
        >
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="type-table font-semibold text-fg">{t('nodes.coreSetup.presets.title')}</span>
            <span className="type-meta text-fg-secondary">{t('nodes.coreSetup.presets.subtitle')}</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {CORE_QUICK_PRESETS.map((preset) => (
              <Link
                key={preset.id}
                to="/nodes/$id/core/edit"
                params={{ id: String(node.id) }}
                search={{ driver: preset.driver, preset: preset.id }}
                title={t(preset.descriptionId)}
                data-testid={`core-preset-${preset.id}`}
                className={getButtonClassName('secondary', 'sm')}
              >
                {t(preset.labelId)}
              </Link>
            ))}
          </div>
        </section>
      ) : null}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        {cards.map((card) => {
          const info = resolveInstalledCoreInfo(node, card.type);
          const badgeTone =
            info.state === 'installed' ? 'ok' : info.state === 'not_installed' ? 'warn' : 'muted';
          const badgeLabel =
            info.state === 'installed'
              ? info.version
                ? t('nodes.coreSetup.installedBadge', { version: info.version })
                : t('nodes.coreSetup.installedNoVersion')
              : info.state === 'not_installed'
                ? t('nodes.coreSetup.notInstalledBadge')
                : t('nodes.coreSetup.unknownBadge');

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
              className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
            >
              <div className="flex flex-1 flex-col gap-3">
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

                {info.state === 'not_installed' && card.type === 'haproxy' ? (
                  <div className="mt-auto flex flex-col gap-2 pt-2">
                    <div className="flex items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-2.5 py-1.5">
                      <code className="type-mono-sm break-all text-fg">{haproxyCommand}</code>
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={t('nodes.coreSetup.copyCommandAria')}
                        leftIcon={<Copy size={13} />}
                        onClick={handleCopyCommand}
                      />
                    </div>
                  </div>
                ) : null}
              </div>

              {canMutate ? (
                <div className="flex min-h-8 flex-wrap items-center gap-2 border-t border-line-hairline pt-3.5">
                  {info.state !== 'not_installed' ? (
                    <>
                      <Link
                        to="/nodes/$id/core/edit"
                        params={{ id: String(node.id) }}
                        search={{ driver: card.type }}
                        data-testid={`activate-core-${card.type}`}
                        className={getButtonClassName('primary', 'sm')}
                      >
                        <span>{card.configureLabel}</span>
                        <span aria-hidden="true">→</span>
                      </Link>

                      {onInstall ? (
                        <Button
                          variant="secondary"
                          size="sm"
                          leftIcon={<Download size={13} />}
                          data-testid={
                            card.type === 'singbox' ? 'open-singbox-install-btn' : 'open-xray-install-btn'
                          }
                          disabled={anyActivating || installActive || !node.enabled}
                          onClick={onInstall}
                        >
                          {info.state === 'installed'
                            ? t('nodes.coreTab.updateReinstallShort')
                            : card.type === 'singbox'
                              ? t('nodes.coreInstall.installSingbox')
                              : t('nodes.coreInstall.installXray')}
                        </Button>
                      ) : null}
                    </>
                  ) : card.type === 'haproxy' ? (
                    onRefreshNode ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        leftIcon={<Refresh size={13} />}
                        loading={refreshingNode}
                        disabled={!node.enabled}
                        onClick={onRefreshNode}
                      >
                        {t('nodes.coreSetup.checkAgain')}
                      </Button>
                    ) : null
                  ) : (
                    <>
                      {onInstall ? (
                        <Button
                          variant="primary"
                          size="md"
                          leftIcon={<Download size={14} />}
                          data-testid={
                            card.type === 'singbox' ? 'open-singbox-install-btn' : 'open-xray-install-btn'
                          }
                          disabled={anyActivating || installActive || !node.enabled}
                          onClick={onInstall}
                        >
                          {card.type === 'singbox'
                            ? t('nodes.coreInstall.installSingbox')
                            : t('nodes.coreInstall.installXray')}
                        </Button>
                      ) : null}
                    </>
                  )}
                </div>
              ) : null}
            </div>
          );
        })}
      </div>
    </section>
  );
}
