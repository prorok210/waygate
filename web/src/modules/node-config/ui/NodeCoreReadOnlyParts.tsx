import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { cn } from '@/common/cn';
import { useCopyFeedback } from '@/common/hooks/useCopyFeedback';
import {
  Button,
  Check,
  Copy,
  CopyableValue,
  EditIcon,
  EyeOff,
  EyeOpen,
  NavChains,
  Pill,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../model/configSyntax';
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
    <div className="flex min-h-[38px] items-start justify-between gap-4 border-t border-line-divider py-2 first:border-t-0 first:pt-0 last:pb-0">
      <dt className="shrink-0 pt-0.5 text-[0.8125rem] text-fg-secondary">{label}</dt>
      <dd className="flex min-w-0 flex-1 items-center justify-end text-right break-words [overflow-wrap:anywhere]">
        {children}
      </dd>
    </div>
  );
}

export function SpecBlockRow({
  label,
  lines,
  copyValue,
  testId,
}: {
  label: string;
  lines: readonly string[];
  copyValue?: string;
  testId?: string;
}) {
  const { toast } = useToast();
  const { t } = useI18n();
  const textToCopy = copyValue ?? lines.join('\n');
  const { copiedKey, copy } = useCopyFeedback({
    onSuccess: () => toast({ severity: 'success', title: t('common.copied', { label }) }),
    onError: () => toast({ severity: 'error', title: t('common.copyFailed') }),
  });
  const isCopied = copiedKey === textToCopy;

  return (
    <div
      data-testid={testId}
      className="flex flex-col gap-2 border-t border-line-divider py-2.5 first:border-t-0 first:pt-0 last:pb-0"
    >
      <div className="flex items-center justify-between gap-2">
        <dt className="text-[0.8125rem] text-fg-secondary">{label}</dt>
        {textToCopy.trim() ? (
          <button
            type="button"
            onClick={() => void copy(textToCopy, textToCopy)}
            aria-label={`${t('common.copy')} ${label}`}
            title={t('common.copy')}
            className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-sm px-1.5 text-[0.75rem] font-medium text-fg-muted transition-colors hover:bg-elevated hover:text-fg focus-visible:outline-2 focus-visible:outline-focus-ring"
          >
            {isCopied ? (
              <Check size={12} className="text-ok" aria-hidden="true" />
            ) : (
              <Copy size={12} aria-hidden="true" />
            )}
            <span>{isCopied ? t('common.copiedShort') : t('common.copy')}</span>
          </button>
        ) : null}
      </div>
      <dd className="m-0 max-h-44 overflow-auto rounded-md border border-line-hairline bg-input/70 px-3 py-2">
        <div
          translate="no"
          className="mono flex flex-col gap-0.5 text-left text-[0.75rem] leading-relaxed text-fg break-all"
        >
          {lines.map((line, index) => (
            <span key={`${index}-${line}`}>{line}</span>
          ))}
        </div>
      </dd>
    </div>
  );
}

export function ChainLinkPill({ chain }: { chain: { id: number; name: string } }) {
  return (
    <Link
      to="/chains/$id"
      params={{ id: String(chain.id) }}
      onClick={(event) => event.stopPropagation()}
      className="waygate-pill inline-flex h-9 max-w-[14rem] min-w-0 items-center gap-1.5 rounded-sm bg-accent-tint px-2 text-[0.75rem] font-medium text-accent-signal transition-colors hover:bg-elevated-hover focus-visible:outline-2 focus-visible:outline-focus-ring md:h-6"
    >
      <NavChains size={12} className="shrink-0 opacity-85" aria-hidden="true" />
      <span translate="no" className="waygate-pill-label truncate">
        {chain.name}
      </span>
    </Link>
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
  return <CopyableValue value={value} display={display} label={label} align="end" className="text-fg" />;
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
