import { useState } from 'react';
import type { SecurityWebhookStatusDTO } from '../../api/types';
import { Copy } from '../../components/icons';
import {
  Button,
  InlineAlertBanner,
  InsetMiniTile,
  Skeleton,
  StatusBadge,
  useToast,
} from '../../components/ui';

export interface WebhookStatusPanelProps {
  status: SecurityWebhookStatusDTO | undefined;
  loading: boolean;
  error: string | null;
  onRetry: () => void;
}

export function WebhookStatusPanel({ status, loading, error, onRetry }: WebhookStatusPanelProps) {
  const { toast } = useToast();
  const [copied, setCopied] = useState(false);

  if (error) {
    return (
      <div className="waygate-card rounded-[16px] border border-white/8 bg-[#111118] p-4">
        <InlineAlertBanner severity="error" message={error} action={{ label: 'Retry', onClick: onRetry }} />
      </div>
    );
  }

  if (loading || !status) {
    return (
      <div className="waygate-card flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <Skeleton variant="text" width="40%" />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <Skeleton variant="card" height="72px" />
          <Skeleton variant="card" height="72px" />
          <Skeleton variant="card" height="72px" />
          <Skeleton variant="card" height="72px" />
          <Skeleton variant="card" height="72px" />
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
      toast({
        severity: 'success',
        title: 'Webhook curl command copied',
      });
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast({
        severity: 'error',
        title: 'Clipboard unavailable',
        description: 'Copy the curl command directly from the code block below.',
      });
    }
  };

  return (
    <section
      aria-label="Inbound Security Webhook Status"
      className="waygate-card flex flex-col gap-5 rounded-[16px] border border-white/8 bg-[#111118] p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-1">
          <div className="flex items-center gap-2.5">
            <h2 className="type-heading text-[#F8FAFC]">Security Webhook Receiver</h2>
            <StatusBadge
              variant={status.enabled ? 'active' : 'disabled'}
              label={status.enabled ? 'Enabled' : 'Disabled'}
            />
          </div>
          <p className="type-body text-[#A0A4B8]">
            Read-only configuration for inbound host security alerts (e.g., fail2ban, CrowdSec, or SSH guard).
            Secrets are never returned by the API.
          </p>
        </div>
      </div>

      {!status.enabled ? (
        <InlineAlertBanner
          severity="warning"
          code="503"
          message="Inbound security webhook is currently disabled on the control plane. Requests to the endpoint return 503 service_unavailable until configured in server config."
        />
      ) : null}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <InsetMiniTile
          label="Status"
          value={status.enabled ? 'Enabled' : 'Disabled'}
          tone={status.enabled ? 'ok' : 'default'}
        />
        <InsetMiniTile label="Endpoint Path" value={status.endpoint_path} />
        <InsetMiniTile label="Auth Header" value={status.auth_header} />
        <InsetMiniTile label="Rate Limit" value={`${status.rate_limit_per_min}`} secondary="req/min" />
        <InsetMiniTile
          label="Max Body Size"
          value={`${status.max_body_bytes.toLocaleString('en-US')}`}
          secondary="bytes"
        />
      </div>

      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="type-table text-[#F8FAFC]">Example Synthetic Webhook Request</span>
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Copy size={14} />}
            onClick={() => {
              void handleCopyCurl();
            }}
          >
            {copied ? 'Copied' : 'Copy curl Example'}
          </Button>
        </div>
        <pre
          translate="no"
          className="type-mono overflow-x-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-4 text-[#A5B4FC]"
        >
          <code>{curlSnippet}</code>
        </pre>
      </div>
    </section>
  );
}
