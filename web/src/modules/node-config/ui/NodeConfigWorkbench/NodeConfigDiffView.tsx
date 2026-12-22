import { useRef, useState } from 'react';
import type { UIEvent } from 'react';
import { cn } from '@/common/cn';
import { Button, CloseButton, EyeOff, EyeOpen, InlineAlertBanner, SegmentedControl, Tabs } from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../../model/configSyntax';
import type { DiffLine, SideBySideRow } from '../../model/configSyntax';
import { renderSyntaxTokens } from './syntaxHighlight';

type MobilePaneTab = 'candidate' | 'deployed' | 'unified';
type DesktopDiffLayout = 'split' | 'unified';

export interface NodeConfigDiffViewProps {
  agentAddr: string;
  configFormat: string;
  candidateText: string;
  deployedText: string;
  candidateHash: string;
  deployedHash: string;
  secretsMasked: boolean;
  revealSecrets?: boolean;
  onToggleRevealSecrets?: () => void;
  onClose?: () => void;
  closeLabel?: string;
  deployedFetchError?: string;
  diffLines: readonly DiffLine[];
  sideBySideRows: readonly SideBySideRow[];
}

export function NodeConfigDiffView({
  agentAddr,
  configFormat,
  candidateText,
  deployedText,
  candidateHash,
  deployedHash,
  secretsMasked,
  revealSecrets = false,
  onToggleRevealSecrets,
  onClose,
  closeLabel = 'Close dialog',
  deployedFetchError,
  diffLines,
  sideBySideRows,
}: NodeConfigDiffViewProps) {
  const { t } = useI18n();
  const [desktopLayout, setDesktopLayout] = useState<DesktopDiffLayout>('split');
  const [mobilePane, setMobilePane] = useState<MobilePaneTab>('candidate');
  const showRevealToggle = Boolean(
    onToggleRevealSecrets &&
    (revealSecrets ||
      secretsMasked ||
      candidateText.includes('[REDACTED]') ||
      deployedText.includes('[REDACTED]')),
  );

  const leftPaneRef = useRef<HTMLDivElement | null>(null);
  const rightPaneRef = useRef<HTMLDivElement | null>(null);
  const syncingScrollRef = useRef(false);

  const handleLeftScroll = (event: UIEvent<HTMLDivElement>) => {
    if (syncingScrollRef.current) return;
    const other = rightPaneRef.current;
    if (!other) return;
    syncingScrollRef.current = true;
    other.scrollTop = event.currentTarget.scrollTop;
    requestAnimationFrame(() => {
      syncingScrollRef.current = false;
    });
  };

  const handleRightScroll = (event: UIEvent<HTMLDivElement>) => {
    if (syncingScrollRef.current) return;
    const other = leftPaneRef.current;
    if (!other) return;
    syncingScrollRef.current = true;
    other.scrollTop = event.currentTarget.scrollTop;
    requestAnimationFrame(() => {
      syncingScrollRef.current = false;
    });
  };

  const renderUnifiedLines = () =>
    diffLines.map((line, idx) => (
      <div
        key={`u-${idx}`}
        data-diff-type={line.type}
        className={cn(
          'flex min-w-max items-baseline border-l-2 px-3',
          line.type === 'add'
            ? 'border-ok bg-diff-add'
            : line.type === 'del'
              ? 'border-crit bg-diff-del'
              : 'border-transparent',
        )}
      >
        <span className="w-8 shrink-0 pr-2 text-right text-line-control select-none">
          {String(line.candidateLineNo ?? line.deployedLineNo ?? '').padStart(2, '0')}
        </span>
        <span
          className={cn(
            'w-4 shrink-0 select-none',
            line.type === 'add' ? 'text-ok' : line.type === 'del' ? 'text-crit' : 'text-transparent',
          )}
        >
          {line.type === 'add' ? '+' : line.type === 'del' ? '-' : ' '}
        </span>
        <pre translate="no" className="m-0 whitespace-pre text-fg">
          {renderSyntaxTokens(tokenizeConfigLine(line.text, configFormat))}
        </pre>
      </div>
    ));

  return (
    <div className="flex flex-col">
      {/* Desktop Layout Toggle */}
      <div className="hidden items-center justify-between gap-3 border-b border-line-divider bg-rail px-4 py-2.5 xl:flex">
        <div className="flex items-center gap-2.5">
          <SegmentedControl
            aria-label={t('nodes.workbench.diffModeAria')}
            value={desktopLayout}
            onValueChange={setDesktopLayout}
            options={[
              { value: 'split', label: t('nodes.workbench.diffSplit') },
              { value: 'unified', label: t('nodes.workbench.diffUnified') },
            ]}
          />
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
        </div>
        {onClose ? <CloseButton aria-label={closeLabel} onClick={onClose} /> : null}
      </div>

      {/* Desktop View (>= 1280px) */}
      <div className="hidden p-4 xl:block">
        {desktopLayout === 'unified' ? (
          <div className="overflow-hidden rounded-md border border-line-hairline bg-input">
            <div className="max-h-[540px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6">
              {renderUnifiedLines()}
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-2 gap-3">
            <div className="flex min-w-0 flex-col overflow-hidden rounded-md border border-line-hairline bg-input">
              <div className="flex items-center justify-between border-b border-line-divider px-3.5 py-2">
                <span translate="no" className="type-mono-sm text-fg">
                  {t('nodes.workbench.diffRenderedHeader', {
                    hash: candidateHash ? candidateHash.slice(0, 8) : 'pending',
                  })}
                </span>
              </div>
              <div
                ref={leftPaneRef}
                onScroll={handleLeftScroll}
                className="max-h-[500px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6"
              >
                {sideBySideRows.map((row, idx) => (
                  <div
                    key={`l-${idx}`}
                    data-diff-type={row.leftType}
                    className={cn(
                      'flex min-w-max items-baseline border-l-2 px-3',
                      row.leftType === 'add' ? 'border-ok bg-diff-add' : 'border-transparent',
                    )}
                  >
                    <span className="w-8 shrink-0 pr-2 text-right text-line-control select-none">
                      {row.leftLineNo !== null ? String(row.leftLineNo).padStart(2, '0') : ''}
                    </span>
                    <span
                      className={cn(
                        'w-4 shrink-0 select-none',
                        row.leftType === 'add' ? 'text-ok' : 'text-transparent',
                      )}
                    >
                      {row.leftType === 'add' ? '+' : ' '}
                    </span>
                    <pre translate="no" className="m-0 whitespace-pre text-fg">
                      {row.leftType === 'empty'
                        ? ' '
                        : renderSyntaxTokens(tokenizeConfigLine(row.leftText, configFormat))}
                    </pre>
                  </div>
                ))}
              </div>
            </div>

            <div className="flex min-w-0 flex-col overflow-hidden rounded-md border border-line-hairline bg-input">
              <div className="flex items-center justify-between border-b border-line-divider px-3.5 py-2">
                <span translate="no" className="type-mono-sm text-fg">
                  {t('nodes.workbench.diffDeployedHeader', {
                    addr: agentAddr,
                    hash: deployedHash ? deployedHash.slice(0, 8) : 'none',
                  })}
                </span>
              </div>
              {deployedFetchError ? (
                <div className="p-3">
                  <InlineAlertBanner
                    severity="warning"
                    code="DEPLOYED_FETCH_FAILED"
                    message={deployedFetchError}
                  />
                </div>
              ) : (
                <div
                  ref={rightPaneRef}
                  onScroll={handleRightScroll}
                  className="max-h-[500px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6"
                >
                  {sideBySideRows.map((row, idx) => (
                    <div
                      key={`r-${idx}`}
                      data-diff-type={row.rightType}
                      className={cn(
                        'flex min-w-max items-baseline border-l-2 px-3',
                        row.rightType === 'del' ? 'border-crit bg-diff-del' : 'border-transparent',
                      )}
                    >
                      <span className="w-8 shrink-0 pr-2 text-right text-line-control select-none">
                        {row.rightLineNo !== null ? String(row.rightLineNo).padStart(2, '0') : ''}
                      </span>
                      <span
                        className={cn(
                          'w-4 shrink-0 select-none',
                          row.rightType === 'del' ? 'text-crit' : 'text-transparent',
                        )}
                      >
                        {row.rightType === 'del' ? '-' : ' '}
                      </span>
                      <pre translate="no" className="m-0 whitespace-pre text-fg">
                        {row.rightType === 'empty'
                          ? ' '
                          : renderSyntaxTokens(tokenizeConfigLine(row.rightText, configFormat))}
                      </pre>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </div>

      {/* Tablet / Mobile Tabbed View (< 1280px) */}
      <div className="flex flex-col gap-3 p-4 xl:hidden">
        <div className="flex items-center justify-between gap-2">
          <Tabs
            aria-label={t('nodes.workbench.diffModeAria')}
            value={mobilePane}
            onValueChange={setMobilePane}
            items={[
              { value: 'candidate', label: t('nodes.workbench.diffMobileCandidate') },
              { value: 'deployed', label: t('nodes.workbench.diffMobileDeployed') },
              { value: 'unified', label: t('nodes.workbench.diffMobileUnified') },
            ]}
          />
          <div className="flex items-center gap-1.5">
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
            {onClose ? <CloseButton aria-label={closeLabel} onClick={onClose} /> : null}
          </div>
        </div>

        <div className="overflow-hidden rounded-md border border-line-hairline bg-input">
          {mobilePane === 'deployed' && deployedFetchError ? (
            <div className="p-3">
              <InlineAlertBanner
                severity="warning"
                code="DEPLOYED_FETCH_FAILED"
                message={deployedFetchError}
              />
            </div>
          ) : (
            <div className="max-h-[380px] overflow-auto py-2 font-mono text-[0.8125rem] leading-6">
              {mobilePane === 'unified'
                ? renderUnifiedLines()
                : (mobilePane === 'candidate' ? candidateText : deployedText).split('\n').map((line, idx) => (
                    <div key={`m-${idx}`} className="flex min-w-max items-baseline px-3">
                      <span className="w-8 shrink-0 pr-2 text-right text-line-control select-none">
                        {String(idx + 1).padStart(2, '0')}
                      </span>
                      <pre translate="no" className="m-0 whitespace-pre text-fg">
                        {renderSyntaxTokens(tokenizeConfigLine(line, configFormat))}
                      </pre>
                    </div>
                  ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
