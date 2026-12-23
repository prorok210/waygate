import { useState } from 'react';
import type { Schemas } from '@/api/types';
import { Button, Copy, InlineAlertBanner, InsetMiniTile, Skeleton, StatusBadge, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface WebhookStatusPanelProps {
  status: Schemas['SecurityWebhookStatusDTO'] | undefined;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
}

function buildWebhookCurlAuthHeaders(authHeader: string): string[] {
  const parts = authHeader
    .split(/\s+or\s+/i)
    .map((part) => part.trim())
    .filter(Boolean);
  if (parts.length === 0) {
    return ['Authorization: Bearer <WEBHOOK_SECRET>'];
  }
  return parts.map((part) => {
    if (part.includes(':')) {
      return part.replace(/<[^>]+>/g, '<WEBHOOK_SECRET>');
    }
    if (part.toLowerCase() === 'authorization') {
      return 'Authorization: Bearer <WEBHOOK_SECRET>';
    }
    return `${part}: <WEBHOOK_SECRET>`;
  });
}

function CopyableMetaTile({
  label,
  value,
  copyAria,
  onCopy,
}: {
  label: string;
  value: string;
  copyAria: string;
  onCopy: () => void;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5 rounded-md border border-line-divider bg-input px-3 py-2.5">
      <div className="flex items-center justify-between gap-2">
        <span className="type-meta text-fg-secondary">{label}</span>
        <Button
          variant="ghost"
          size="sm"
          className="h-6 shrink-0 px-1.5"
          aria-label={copyAria}
          title={copyAria}
          onClick={onCopy}
        >
          <Copy size={13} />
        </Button>
      </div>
      <span translate="no" className="type-mono-sm break-all whitespace-normal text-fg">
        {value}
      </span>
    </div>
  );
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
  const authHeaders = buildWebhookCurlAuthHeaders(status.auth_header);
  const primaryAuthHeader = authHeaders[0] ?? 'Authorization: Bearer <WEBHOOK_SECRET>';
  const altAuthComment =
    authHeaders.length > 1 ? `# Alternative header: -H "${authHeaders.slice(1).join('" or -H "')}"` : null;
  const curlSnippet = [
    ...(altAuthComment ? [altAuthComment] : []),
    `curl -X POST "https://admin.example.com${endpointPath}" \\`,
    `  -H "Content-Type: application/json" \\`,
    `  -H "${primaryAuthHeader}" \\`,
    `  -d '{"source":"fail2ban","severity":"warning","message":"Banned 198.51.100.42 on sshd","node":"edge-eu-01"}'`,
  ].join('\n');

  const copyValue = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      toast({ severity: 'success', title: t('alerts.webhook.tileCopiedTitle', { label }) });
    } catch {
      toast({
        severity: 'error',
        title: t('alerts.webhook.toastClipboardTitle'),
        description: t('alerts.webhook.toastClipboardDesc'),
      });
    }
  };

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

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <InsetMiniTile
          label={t('alerts.webhook.tileStatus')}
          value={status.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
          tone={status.enabled ? 'ok' : 'default'}
        />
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

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <CopyableMetaTile
          label={t('alerts.webhook.tileEndpoint')}
          value={status.endpoint_path}
          copyAria={t('alerts.webhook.copyValueAria', { label: t('alerts.webhook.tileEndpoint') })}
          onCopy={() => void copyValue(status.endpoint_path, t('alerts.webhook.tileEndpoint'))}
        />
        <CopyableMetaTile
          label={t('alerts.webhook.tileAuthHeader')}
          value={status.auth_header}
          copyAria={t('alerts.webhook.copyValueAria', { label: t('alerts.webhook.tileAuthHeader') })}
          onCopy={() => void copyValue(status.auth_header, t('alerts.webhook.tileAuthHeader'))}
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
