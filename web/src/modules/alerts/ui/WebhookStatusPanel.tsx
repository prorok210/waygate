import { useState } from 'react';
import type { SecurityWebhookStatusDTO } from '@/api/types';
import { Button, Copy, InlineAlertBanner, InsetMiniTile, Skeleton, StatusBadge, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface WebhookStatusPanelProps {
  status: SecurityWebhookStatusDTO | undefined;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
}

export function WebhookStatusPanel({ status, loading, error, onRetry }: WebhookStatusPanelProps) {
  const { toast } = useToast();
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);

  if (error) {
    return (
      <div className="waygate-card rounded-lg border border-line-hairline bg-surface p-4">
        <InlineAlertBanner
          severity="error"
          message={error}
          action={{ label: t('alerts.webhook.retry'), onClick: onRetry }}
        />
      </div>
    );
  }

  if (loading || !status) {
    return (
      <div className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5">
        <Skeleton variant="text" width="40%" />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          {[0, 1, 2, 3, 4].map((idx) => (
            <Skeleton key={idx} variant="card" height="72px" />
          ))}
        </div>
      </div>
    );
  }

  const endpointPath = status.endpoint_path.startsWith('/')
    ? status.endpoint_path
    : `/${status.endpoint_path}`;
  const curlSnippet = [
    `curl -X POST "https://admin.example.com${endpointPath}" \\`,
    `  -H "Content-Type: application/json" \\`,
    `  -H "${status.auth_header}: Bearer <WEBHOOK_SECRET>" \\`,
    `  -d '{"source":"fail2ban","severity":"warning","message":"Banned 198.51.100.42 on sshd","node":"edge-eu-01"}'`,
  ].join('\n');

  const handleCopyCurl = async () => {
    try {
      await navigator.clipboard.writeText(curlSnippet);
      setCopied(true);
      toast({ severity: 'success', title: t('alerts.webhook.toastCopiedTitle') });
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast({
        severity: 'error',
        title: t('alerts.webhook.toastClipboardTitle'),
        description: t('alerts.webhook.toastClipboardDesc'),
      });
    }
  };

  return (
    <section
      aria-label={t('alerts.webhook.sectionLabel')}
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2.5">
            <h2 className="type-heading text-fg">{t('alerts.webhook.title')}</h2>
            <StatusBadge
              variant={status.enabled ? 'active' : 'disabled'}
              label={status.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
            />
          </div>
          <p className="type-body text-fg-secondary">{t('alerts.webhook.subtitle')}</p>
        </div>
      </div>

      {!status.enabled ? (
        <InlineAlertBanner severity="warning" code="503" message={t('alerts.webhook.disabledMessage')} />
      ) : null}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <InsetMiniTile
          label={t('alerts.webhook.tileStatus')}
          value={status.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
          tone={status.enabled ? 'ok' : 'default'}
        />
        <InsetMiniTile label={t('alerts.webhook.tileEndpoint')} value={status.endpoint_path} />
        <InsetMiniTile label={t('alerts.webhook.tileAuthHeader')} value={status.auth_header} />
        <InsetMiniTile
          label={t('alerts.webhook.tileRateLimit')}
          value={`${status.rate_limit_per_min}`}
          secondary={t('alerts.webhook.tileRateLimitUnit')}
        />
        <InsetMiniTile
          label={t('alerts.webhook.tileMaxBody')}
          value={status.max_body_bytes.toLocaleString('en-US')}
          secondary={t('alerts.webhook.tileMaxBodyUnit')}
        />
      </div>

      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="type-table text-fg">{t('alerts.webhook.curlHeading')}</span>
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Copy size={14} />}
            onClick={() => {
              void handleCopyCurl();
            }}
          >
            {copied ? t('alerts.webhook.copied') : t('alerts.webhook.copyCurl')}
          </Button>
        </div>
        <pre
          translate="no"
          className="type-mono overflow-x-auto rounded-md border border-line-hairline bg-input p-4 text-fg-code"
        >
          <code>{curlSnippet}</code>
        </pre>
      </div>
    </section>
  );
}
