import { useState } from 'react';
import type { Schemas } from '@/api/types';
import {
  Button,
  CloseButton,
  Copy,
  EyeOff,
  EyeOpen,
  InlineAlertBanner,
  Pill,
  Skeleton,
  Tabs,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../../model/configSyntax';
import { renderSyntaxTokens } from './syntaxHighlight';

export type PreviewPaneTab = 'config' | 'vless' | 'clash' | 'singbox' | 'xray';

export interface NodeConfigPreviewViewProps {
  configFormat: string;
  renderedFilename: string;
  candidateText: string;
  candidateHash: string;
  secretsMasked: boolean;
  revealSecrets?: boolean;
  previewPending?: boolean;
  subscriptionPreviews?: Schemas['NodeSubscriptionPreviewsDTO'] | null;
  onToggleRevealSecrets?: () => void;
  onCopy: (text: string, isConfig: boolean) => void;
  onClose?: () => void;
  closeLabel?: string;
}

export function NodeConfigPreviewView({
  configFormat,
  renderedFilename,
  candidateText,
  candidateHash,
  secretsMasked,
  revealSecrets = false,
  previewPending = false,
  subscriptionPreviews,
  onToggleRevealSecrets,
  onCopy,
  onClose,
  closeLabel,
}: NodeConfigPreviewViewProps) {
  const { t } = useI18n();
  const resolvedCloseLabel = closeLabel ?? t('common.close');
  const [activeTab, setActiveTab] = useState<PreviewPaneTab>('config');

  const hasSubTabs = Boolean(subscriptionPreviews);
  const effectiveTab: PreviewPaneTab = hasSubTabs ? activeTab : 'config';

  const tabItems: Array<{ value: PreviewPaneTab; label: string }> = [
    { value: 'config', label: renderedFilename || t('nodes.workbench.previewTabConfig') },
    ...(hasSubTabs
      ? [
          { value: 'vless' as const, label: t('nodes.workbench.previewTabVless') },
          { value: 'clash' as const, label: t('nodes.workbench.previewTabClash') },
          { value: 'singbox' as const, label: t('nodes.workbench.previewTabSingbox') },
          { value: 'xray' as const, label: t('nodes.workbench.previewTabXray') },
        ]
      : []),
  ];

  const activeText = (() => {
    if (effectiveTab === 'config') return candidateText;
    if (!subscriptionPreviews) return '';
    switch (effectiveTab) {
      case 'vless':
        return subscriptionPreviews.vless;
      case 'clash':
        return subscriptionPreviews.clash;
      case 'singbox':
        return subscriptionPreviews.singbox;
      case 'xray':
        return subscriptionPreviews.xray;
    }
  })();

  const activeSyntaxFormat =
    effectiveTab === 'config'
      ? configFormat
      : effectiveTab === 'singbox' || effectiveTab === 'xray'
        ? 'json'
        : 'text';

  const isSubTab = effectiveTab !== 'config';
  const showEmptySubState = isSubTab && subscriptionPreviews && subscriptionPreviews.endpoints_count === 0;
  const syntheticInboundTags = subscriptionPreviews?.synthetic_inbounds ?? [];
  const syntheticInboundsDisplay = syntheticInboundTags
    .map((tag) => (tag === '' ? t('nodes.coreTab.clientInboundsPrimaryBadge') : tag))
    .join(', ');
  const showSyntheticHeaderBadge =
    Boolean(subscriptionPreviews?.synthetic) && syntheticInboundTags.length === 0;
  const showRevealToggle = Boolean(
    !isSubTab &&
    onToggleRevealSecrets &&
    (revealSecrets || secretsMasked || candidateText.includes('[REDACTED]')),
  );
  const lines = activeText ? activeText.split('\n') : [];

  return (
    <div
      data-testid="node-config-preview-view"
      aria-busy={previewPending || undefined}
      data-loading={previewPending ? 'true' : 'false'}
      className="flex flex-col"
    >
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b border-line-divider bg-rail px-4">
        <div className="flex min-w-0 flex-1 items-center gap-3 overflow-x-auto overflow-y-hidden [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
          <Tabs<PreviewPaneTab>
            variant="underline"
            aria-label={t('nodes.workbench.previewTabsAria')}
            value={effectiveTab}
            onValueChange={setActiveTab}
            listClassName="border-b-0 flex-nowrap gap-4 pb-px"
            items={tabItems}
          />
          {!isSubTab && candidateHash ? (
            <span
              translate="no"
              className="type-mono-sm shrink-0 border-l border-line-divider pl-3 text-fg-muted"
            >
              sha256:{candidateHash.slice(0, 8)}
            </span>
          ) : null}
          {isSubTab && subscriptionPreviews ? (
            <div className="flex shrink-0 items-center gap-2 border-l border-line-divider pl-3">
              {showSyntheticHeaderBadge ? (
                <Pill size="sm" className="border-transparent bg-info-tint text-info">
                  {t('nodes.workbench.previewSyntheticBadge')}
                </Pill>
              ) : null}
              <span className="type-mono-sm whitespace-nowrap text-fg-muted">
                {t('nodes.workbench.previewEndpointsCount', { count: subscriptionPreviews.endpoints_count })}
              </span>
            </div>
          ) : null}
        </div>

        <div className="flex shrink-0 items-center gap-1.5 py-1.5">
          {previewPending && (activeText || showEmptySubState) ? (
            <span
              data-testid="node-config-preview-loading"
              role="status"
              aria-live="polite"
              className="type-meta inline-flex items-center gap-1.5 pr-1 text-fg-muted"
            >
              <span
                aria-hidden="true"
                className="animate-spin-fast inline-block size-3 shrink-0 rounded-full border-2 border-current border-t-transparent"
              />
              <span>{t('common.loading')}</span>
            </span>
          ) : null}
          {showRevealToggle && onToggleRevealSecrets ? (
            <Button
              variant="ghost"
              size="sm"
              leftIcon={revealSecrets ? <EyeOff size={13} /> : <EyeOpen size={13} />}
              aria-pressed={revealSecrets}
              onClick={onToggleRevealSecrets}
            >
              {revealSecrets ? t('nodes.workbench.maskSecrets') : t('nodes.workbench.revealSecrets')}
            </Button>
          ) : null}
          <Button
            variant="ghost"
            size="sm"
            leftIcon={<Copy size={13} />}
            disabled={!activeText}
            onClick={() => onCopy(activeText, !isSubTab)}
          >
            {t('nodes.workbench.copy')}
          </Button>
          {onClose ? <CloseButton aria-label={resolvedCloseLabel} onClick={onClose} /> : null}
        </div>
      </div>

      <div className="flex flex-col gap-3 p-4">
        {isSubTab && syntheticInboundTags.length > 0 && !showEmptySubState ? (
          <InlineAlertBanner
            severity="info"
            message={t('nodes.workbench.previewSyntheticInboundsBanner', {
              list: syntheticInboundsDisplay,
            })}
          />
        ) : null}
        {previewPending && !activeText && !showEmptySubState ? (
          <Skeleton variant="card" className="h-72" />
        ) : showEmptySubState ? (
          <InlineAlertBanner
            severity="warning"
            code={t('nodes.workbench.previewNoEndpointsTitle')}
            message={t('nodes.workbench.previewNoEndpointsBody')}
          />
        ) : (
          <div className="overflow-hidden rounded-md border border-line-hairline bg-input">
            <div
              tabIndex={0}
              data-testid="node-config-preview-code"
              className="max-h-[540px] overflow-auto py-3 font-mono text-[0.8125rem] leading-6 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring"
            >
              {lines.map((line, idx) => (
                <div
                  key={idx}
                  className={
                    effectiveTab === 'vless'
                      ? 'flex items-baseline px-4'
                      : 'flex min-w-max items-baseline px-4'
                  }
                >
                  <span className="w-8 shrink-0 pr-3 text-right text-fg-muted select-none">
                    {String(idx + 1).padStart(2, '0')}
                  </span>
                  <pre
                    translate="no"
                    className={
                      effectiveTab === 'vless'
                        ? 'm-0 whitespace-pre-wrap break-all text-fg'
                        : 'm-0 whitespace-pre text-fg'
                    }
                  >
                    {activeSyntaxFormat === 'text'
                      ? line
                      : renderSyntaxTokens(tokenizeConfigLine(line, activeSyntaxFormat))}
                  </pre>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
