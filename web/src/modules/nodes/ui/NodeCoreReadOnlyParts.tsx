import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import type { NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import { Button, Check, Copy, EditIcon, EyeOff, EyeOpen, Pill, useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../model/configSyntax';
import type { XrayResolvedConfig } from '../model/nodeCoreModel';
import { renderSyntaxTokens } from './NodeConfigWorkbench/syntaxHighlight';

export interface SpecCardProps {
  title: string;
  eyebrow?: string;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
}

export function SpecCard({ title, eyebrow, action, children, className, bodyClassName }: SpecCardProps) {
  return (
    <section
      className={cn(
        'waygate-card flex flex-col rounded-lg border border-line-hairline bg-surface p-4 sm:p-5',
        className,
      )}
    >
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h3 className="type-heading text-fg">{title}</h3>
        <div className="flex items-center gap-2">
          {eyebrow ? (
            <span className="mono text-[0.6875rem] font-semibold tracking-[0.06em] text-fg-muted uppercase">
              {eyebrow}
            </span>
          ) : null}
          {action}
        </div>
      </div>
      <div className={cn('flex flex-1 flex-col', bodyClassName)}>{children}</div>
    </section>
  );
}

export function SpecRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-[38px] items-center justify-between gap-4 border-t border-line-divider py-2 first:border-t-0 first:pt-0 last:pb-0">
      <dt className="shrink-0 text-[0.8125rem] text-fg-secondary">{label}</dt>
      <dd className="flex min-w-0 items-center justify-end text-right">{children}</dd>
    </div>
  );
}

export function CopyableSpecValue({
  label,
  value,
  display,
}: {
  label: string;
  value: string;
  display?: string;
}) {
  const { toast } = useToast();
  const { t } = useI18n();
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: () => toast({ severity: 'success', title: t('common.copied', { label }) }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });

  if (!value.trim()) {
    return <span className="type-mono-sm text-fg-muted">—</span>;
  }

  const isCopied = copiedKey === value;
  const copyLabel = t('common.copy');
  const shown = display ?? value;

  return (
    <button
      type="button"
      onClick={() => void copy(value, value)}
      title={`${copyLabel}: ${value}`}
      aria-label={`${copyLabel} ${shown}`}
      className="group type-mono-sm inline-flex max-w-full min-w-0 cursor-pointer items-center justify-end gap-1.5 rounded-sm py-0.5 pr-0 pl-1.5 text-right text-fg transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:text-accent-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
    >
      <span
        aria-hidden="true"
        className={cn(
          'shrink-0 transition-opacity',
          isCopied
            ? 'text-ok opacity-100'
            : 'text-fg-muted opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100',
        )}
      >
        {isCopied ? <Check size={11} /> : <Copy size={11} />}
      </span>
      <span translate="no" className="truncate">
        {shown}
      </span>
    </button>
  );
}

export interface NodeRawConfigReadOnlyCardProps {
  nodeId: number;
  filename: string;
  configFormat: string;
  content: string;
  revealSecrets: boolean;
  onToggleRevealSecrets: () => void;
  onCopy: () => void;
}

export function NodeRawConfigReadOnlyCard({
  nodeId,
  filename,
  configFormat,
  content,
  revealSecrets,
  onToggleRevealSecrets,
  onCopy,
}: NodeRawConfigReadOnlyCardProps) {
  const { t } = useI18n();
  const lines = (content || '').split('\n');

  return (
    <SpecCard
      title={t('nodes.coreTab.rawConfigTitle')}
      action={
        <div className="flex flex-wrap items-center gap-2">
          <Pill size="sm" translate="no" className="mono border-line-hairline bg-input text-fg-secondary">
            {filename}
          </Pill>
          <Button
            variant="ghost"
            size="sm"
            leftIcon={revealSecrets ? <EyeOff size={14} /> : <EyeOpen size={14} />}
            onClick={onToggleRevealSecrets}
          >
            {revealSecrets ? t('nodes.workbench.maskSecrets') : t('nodes.workbench.revealSecrets')}
          </Button>
          <Button variant="ghost" size="sm" leftIcon={<Copy size={14} />} onClick={onCopy}>
            {t('common.copy')}
          </Button>
          <Link
            to="/nodes/$id/core/edit"
            params={{ id: String(nodeId) }}
            search={{ mode: 'raw' }}
            className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line-rim bg-elevated px-3 text-[0.75rem] font-medium text-fg transition-colors hover:bg-elevated-hover"
          >
            <EditIcon size={13} aria-hidden="true" />
            <span>{t('nodes.coreTab.editRawConfig')}</span>
          </Link>
        </div>
      }
    >
      <div
        tabIndex={0}
        className="max-h-[420px] overflow-auto rounded-md border border-line-hairline bg-input/75 p-3.5"
      >
        <pre translate="no" className="mono text-[0.75rem] leading-5 text-fg">
          {lines.map((line, idx) => (
            <div key={idx} className="whitespace-pre">
              {renderSyntaxTokens(tokenizeConfigLine(line, configFormat))}
            </div>
          ))}
        </pre>
      </div>
    </SpecCard>
  );
}

function isDomainHostname(host: string): boolean {
  const trimmed = host.trim();
  if (!trimmed || trimmed.includes(':')) return false;
  return !/^\d{1,3}(\.\d{1,3}){3}$/.test(trimmed);
}

function formatHostPort(host: string, port?: number): string {
  const trimmed = host.trim();
  if (!trimmed) return '';
  if (!port) return trimmed;
  const wrapped = trimmed.includes(':') && !trimmed.startsWith('[') ? `[${trimmed}]` : trimmed;
  return `${wrapped}:${port}`;
}

export function XrayTlsNoneSpecRows({ values, node }: { values: XrayResolvedConfig; node: NodeDTO }) {
  const { t } = useI18n();
  const isNone = values.security_mode === 'none';
  const cdnDomainFallback = isDomainHostname(values.cdn_host) ? values.cdn_host.trim() : '';
  const effectiveSni = values.tls_sni.trim() || node.public_domain?.trim() || cdnDomainFallback;
  const externalHost = values.cdn_host.trim() || (isNone ? node.public_domain?.trim() || '' : '');
  const externalPort = isNone ? (values.cdn_port ?? 443) : values.cdn_port;
  const externalEndpoint = formatHostPort(externalHost, externalPort);
  const loopbackEndpoint = formatHostPort(values.none_listen_addr, values.direct_port);
  const alpnText = values.tls_alpn.join(', ');

  return (
    <>
      <SpecRow label={t('cores.xrayForm.securityModeLabel')}>
        <Pill size="sm" className={isNone ? 'bg-warn-tint text-warn' : 'bg-teal-tint text-series-teal'}>
          {isNone ? t('cores.xrayForm.securityModeNone') : t('cores.xrayForm.securityModeTls')}
        </Pill>
      </SpecRow>

      {isNone ? (
        <SpecRow label={t('nodes.coreTab.loopbackListenLabel')}>
          <CopyableSpecValue label={t('nodes.coreTab.loopbackListenLabel')} value={loopbackEndpoint} />
        </SpecRow>
      ) : (
        <SpecRow label={t('cores.xrayForm.tlsCertFile')}>
          <CopyableSpecValue label={t('cores.xrayForm.tlsCertFile')} value={values.tls_cert_file} />
        </SpecRow>
      )}

      <SpecRow label={t('cores.xrayForm.tlsSni')}>
        <CopyableSpecValue label={t('cores.xrayForm.tlsSni')} value={effectiveSni} />
      </SpecRow>

      <SpecRow label={t('cores.xrayForm.tlsAlpn')}>
        <span translate="no" className="type-mono-sm text-fg">
          {alpnText || '—'}
        </span>
      </SpecRow>

      {!isNone && values.tls_reject_unknown_sni ? (
        <SpecRow label={t('cores.xrayForm.tlsRejectUnknownSni')}>
          <Pill size="sm" className="bg-ok-tint text-ok">
            {t('common.enabled')}
          </Pill>
        </SpecRow>
      ) : null}

      {externalEndpoint || isNone ? (
        <SpecRow label={t('nodes.coreTab.externalHostLabel')}>
          <CopyableSpecValue label={t('nodes.coreTab.externalHostLabel')} value={externalEndpoint} />
        </SpecRow>
      ) : null}
    </>
  );
}
