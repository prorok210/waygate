import {
  Button,
  Chevron,
  Copy,
  CoreHaproxy,
  CoreSingbox,
  CoreXray,
  Download,
  Lock,
  Refresh,
  StatusBadge,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';

export interface NodeCoreUninstalledGuardProps {
  nodeName: string;
  coreType: 'xray' | 'singbox' | 'haproxy';
  nodeEnabled: boolean;
  installActive: boolean;
  refreshing?: boolean;
  onInstall?: () => void;
  onRefresh?: () => void;
  onBack: () => void;
}

export function NodeCoreUninstalledGuard({
  nodeName,
  coreType,
  nodeEnabled,
  installActive,
  refreshing = false,
  onInstall,
  onRefresh,
  onBack,
}: NodeCoreUninstalledGuardProps) {
  const { t } = useI18n();
  const { toast } = useToast();

  const isHaproxy = coreType === 'haproxy';
  const isSingbox = coreType === 'singbox';
  const coreLabel = isHaproxy ? 'HAProxy' : isSingbox ? 'sing-box' : 'Xray';
  const haproxyCommand = t('nodes.coreSetup.haproxyInstallCommand');

  const handleCopyCommand = () => {
    void navigator.clipboard
      ?.writeText(haproxyCommand)
      .then(() => toast({ severity: 'success', title: t('nodes.coreSetup.commandCopied') }))
      .catch(() => {});
  };

  return (
    <section
      data-testid="node-core-uninstalled-guard"
      className="waygate-card flex flex-col items-center gap-4 rounded-lg border border-line-hairline bg-surface px-6 py-10 text-center"
    >
      <div className="flex items-center gap-2.5">
        <span
          className={isHaproxy ? 'text-series-orchid' : isSingbox ? 'text-series-violet' : 'text-series-teal'}
        >
          {isHaproxy ? (
            <CoreHaproxy size={24} />
          ) : isSingbox ? (
            <CoreSingbox size={24} />
          ) : (
            <CoreXray size={24} />
          )}
        </span>
        <StatusBadge tone="warn" size="sm" label={t('nodes.coreSetup.notInstalledBadge')} />
      </div>

      <div className="flex max-w-md flex-col gap-1.5">
        <h2 className="type-heading flex items-center justify-center gap-2 text-fg">
          <Lock size={15} className="shrink-0 text-warn" aria-hidden="true" />
          <span>{t('nodes.coreEditGuard.title', { core: coreLabel, name: nodeName })}</span>
        </h2>
        <p className="type-meta leading-relaxed text-fg-secondary">
          {isHaproxy
            ? t('nodes.coreEditGuard.haproxyDescription')
            : t('nodes.coreEditGuard.description', { core: coreLabel })}
        </p>
      </div>

      {isHaproxy ? (
        <div className="flex w-full max-w-md items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 py-2 text-left">
          <code className="type-mono-sm break-all text-fg">{haproxyCommand}</code>
          <Button
            variant="ghost"
            size="sm"
            aria-label={t('nodes.coreSetup.copyCommandAria')}
            leftIcon={<Copy size={13} />}
            onClick={handleCopyCommand}
          />
        </div>
      ) : null}

      <div className="flex flex-wrap items-center justify-center gap-2.5 pt-2">
        {isHaproxy ? (
          onRefresh ? (
            <Button
              variant="primary"
              size="md"
              leftIcon={<Refresh size={14} />}
              loading={refreshing}
              disabled={!nodeEnabled}
              onClick={onRefresh}
            >
              {t('nodes.coreSetup.checkAgain')}
            </Button>
          ) : null
        ) : onInstall ? (
          <Button
            variant="primary"
            size="md"
            leftIcon={<Download size={14} />}
            data-testid="guard-install-core-btn"
            disabled={!nodeEnabled || installActive}
            onClick={onInstall}
          >
            {isSingbox ? t('nodes.coreInstall.installSingbox') : t('nodes.coreInstall.installXray')}
          </Button>
        ) : null}

        <Button
          variant="secondary"
          size="md"
          leftIcon={<Chevron direction="left" size={14} />}
          onClick={onBack}
        >
          {t('nodes.coreEditGuard.backToCoreTab')}
        </Button>
      </div>
    </section>
  );
}
