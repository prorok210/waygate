import { useState } from 'react';
import type { MirrorListenMode, MirrorPreflightHint, MirrorPreflightResult } from '@/api/types';
import { Button, InlineAlertBanner, Refresh, StatusBadge, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { SYSTEMD_CAP_NET_BIND_DROPIN_SNIPPET } from '../model/mirrorValidation';

export interface MirrorFormPreflightPanelProps {
  result: MirrorPreflightResult;
  listenMode: MirrorListenMode;
  autoDns?: boolean;
  zoneName?: string;
  pending?: boolean;
  onRecheck?: () => void;
}

export function MirrorFormPreflightPanel({
  result,
  listenMode,
  autoDns = false,
  zoneName,
  pending = false,
  onRecheck,
}: MirrorFormPreflightPanelProps) {
  const { t } = useI18n();
  const { toast } = useToast();
  const [copiedSnippet, setCopiedSnippet] = useState(false);

  const hints = result.hints ?? [];
  const hasCapHint = hints.some((h) => h.code === 'missing_cap_net_bind_service');
  const isCleanPass =
    result.ok && result.errors.length === 0 && result.warnings.length === 0 && hints.length === 0;

  const copySnippet = async (snippet: string) => {
    try {
      if (!navigator.clipboard?.writeText) {
        toast({ severity: 'error', title: t('mirrors.toasts.copyFailed') });
        return;
      }
      await navigator.clipboard.writeText(snippet);
      setCopiedSnippet(true);
      toast({ severity: 'success', title: t('mirrors.form.preflightSnippetCopied') });
      setTimeout(() => setCopiedSnippet(false), 1800);
    } catch {
      toast({ severity: 'error', title: t('mirrors.toasts.copyFailed') });
    }
  };

  if (isCleanPass) {
    return null;
  }

  return (
    <div
      data-testid="mirror-preflight-result"
      className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-input p-3"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-label font-semibold text-fg">
          {result.ok ? t('mirrors.form.preflightPassed') : t('mirrors.form.preflightFailed')}
        </span>
        <div className="flex flex-wrap items-center gap-1.5">
          {result.node_core_type ? (
            <StatusBadge
              tone="muted"
              size="sm"
              label={t('mirrors.form.preflightNodeCore', { core: result.node_core_type })}
            />
          ) : null}
          {result.exit_sni_mux !== undefined ? (
            <StatusBadge
              tone={result.exit_sni_mux ? 'ok' : 'warn'}
              size="sm"
              label={
                result.exit_sni_mux
                  ? t('mirrors.form.preflightExitSniMuxOn')
                  : t('mirrors.form.preflightExitSniMuxOff')
              }
            />
          ) : null}
          <StatusBadge
            tone={result.node_online ? 'ok' : 'crit'}
            label={
              result.node_online
                ? t('mirrors.form.preflightNodeOnline')
                : t('mirrors.form.preflightNodeOffline')
            }
            size="sm"
          />
          {onRecheck ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              loading={pending}
              aria-label={t('mirrors.form.preflightButton')}
              onClick={onRecheck}
              data-testid="mirror-preflight-recheck"
            >
              <Refresh size={13} />
            </Button>
          ) : null}
        </div>
      </div>

      <span className="type-meta text-fg-secondary">
        {listenMode === 'haproxy_sni'
          ? t('mirrors.form.preflightHaproxyNoPrivNeeded')
          : result.can_bind_privileged_port
            ? t('mirrors.form.preflightPrivOk')
            : t('mirrors.form.preflightPrivNo')}
      </span>

      {autoDns ? (
        <span className="type-meta text-fg-secondary">
          {zoneName
            ? t('mirrors.form.preflightAutoDnsZone', { zone: zoneName })
            : t('mirrors.form.preflightAutoDns')}
        </span>
      ) : (
        <span className="type-mono-sm text-fg-muted">
          {result.resolved_ips.length > 0
            ? t('mirrors.form.preflightResolved', { ips: result.resolved_ips.join(', ') })
            : t('mirrors.form.preflightNoDns')}
        </span>
      )}

      {result.errors.map((errMsg, idx) => (
        <span key={`err-${idx}`} className="type-meta text-crit">
          {errMsg}
        </span>
      ))}
      {result.warnings.map((warnMsg, idx) => (
        <span key={`warn-${idx}`} className="type-meta text-warn">
          {warnMsg}
        </span>
      ))}

      {hints.map((hint, idx) => (
        <PreflightHintCard
          key={`${hint.code}-${idx}`}
          hint={hint}
          copied={copiedSnippet}
          onCopy={(snippet) => {
            void copySnippet(snippet);
          }}
        />
      ))}

      {!hasCapHint &&
      listenMode === 'agent_sni_mux' &&
      result.node_online &&
      !result.can_bind_privileged_port ? (
        <PreflightDropInBox
          snippet={SYSTEMD_CAP_NET_BIND_DROPIN_SNIPPET}
          copied={copiedSnippet}
          onCopy={() => {
            void copySnippet(SYSTEMD_CAP_NET_BIND_DROPIN_SNIPPET);
          }}
        />
      ) : null}
    </div>
  );
}

function PreflightHintCard({
  hint,
  copied,
  onCopy,
}: {
  hint: MirrorPreflightHint;
  copied: boolean;
  onCopy: (snippet: string) => void;
}) {
  const { t } = useI18n();

  if (hint.code === 'missing_cap_net_bind_service') {
    const snippet = hint.snippet || SYSTEMD_CAP_NET_BIND_DROPIN_SNIPPET;
    return <PreflightDropInBox snippet={snippet} copied={copied} onCopy={() => onCopy(snippet)} />;
  }

  if (hint.code === 'xray_exit_sni_mux_disabled') {
    return (
      <div data-testid="mirror-preflight-hint-exit-sni-mux">
        <InlineAlertBanner
          severity="warning"
          title={t('mirrors.form.preflightExitSniMuxHintTitle')}
          message={t('mirrors.form.preflightExitSniMuxHintBody')}
        />
      </div>
    );
  }

  return (
    <InlineAlertBanner
      severity={hint.severity === 'error' ? 'error' : 'warning'}
      message={hint.hint ? `${hint.message} — ${hint.hint}` : hint.message}
    />
  );
}

function PreflightDropInBox({
  snippet,
  copied,
  onCopy,
}: {
  snippet: string;
  copied: boolean;
  onCopy: () => void;
}) {
  const { t } = useI18n();
  return (
    <div
      data-testid="mirror-preflight-cap-dropin"
      className="flex flex-col gap-2 rounded-md border border-line-hairline bg-surface-2 p-2.5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-label font-semibold text-fg">{t('mirrors.form.preflightCapDropInTitle')}</span>
        <Button type="button" variant="secondary" size="sm" onClick={onCopy}>
          {copied ? t('mirrors.actions.copied') : t('mirrors.form.preflightCopySnippet')}
        </Button>
      </div>
      <span className="type-meta text-fg-secondary">{t('mirrors.form.preflightCapDropInBody')}</span>
      <pre
        translate="no"
        className="type-mono-sm overflow-x-auto rounded-sm border border-line-hairline bg-surface-1 p-2 text-fg"
      >
        {snippet}
      </pre>
    </div>
  );
}
