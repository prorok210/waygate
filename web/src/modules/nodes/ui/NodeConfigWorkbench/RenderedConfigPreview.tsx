import { cn } from '@/common/cn';
import { Button, CloseButton, Copy, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../../model/configSyntax';
import { renderSyntaxTokens } from './syntaxHighlight';

export interface RenderedConfigPreviewProps {
  text: string;
  configFormat: string;
  filename?: string;
  secretsMasked?: boolean;
  revealSecrets?: boolean;
  hasSyntaxError?: boolean;
  previewPending?: boolean;
  fullHeight?: boolean;
  onRefreshPreview?: () => void;
  onToggleRevealSecrets?: () => void;
  onCopy: () => void;
  onClose?: () => void;
  closeLabel?: string;
}

export function RenderedConfigPreview({
  text,
  configFormat,
  previewPending = false,
  fullHeight = false,
  onCopy,
  onClose,
  closeLabel = 'Close inspector',
}: RenderedConfigPreviewProps) {
  const { t } = useI18n();
  const lines = text ? text.split('\n') : [];

  if (previewPending && !text) {
    return (
      <div className={fullHeight ? 'p-5' : undefined}>
        <Skeleton variant="card" className="h-64" />
      </div>
    );
  }

  return (
    <div
      className={cn(
        'relative overflow-hidden bg-input',
        fullHeight ? 'h-full' : 'rounded-md border border-line-hairline',
      )}
    >
      <div className="absolute top-3 right-3 z-10 flex items-center gap-1.5 rounded-md bg-input/85 p-0.5 backdrop-blur-xs">
        <Button variant="secondary" size="sm" leftIcon={<Copy size={13} />} disabled={!text} onClick={onCopy}>
          {t('nodes.workbench.copy')}
        </Button>
        {onClose ? <CloseButton aria-label={closeLabel} onClick={onClose} /> : null}
      </div>

      <div
        className={cn(
          'overflow-auto py-4 pr-28 font-mono text-[0.8125rem] leading-6',
          fullHeight ? 'h-full' : 'max-h-[calc(100vh-10rem)]',
        )}
      >
        {lines.map((line, idx) => (
          <div key={idx} className="flex min-w-max items-baseline px-4">
            <span className="w-8 shrink-0 pr-3 text-right text-fg-muted select-none">
              {String(idx + 1).padStart(2, '0')}
            </span>
            <pre translate="no" className="m-0 whitespace-pre text-fg">
              {renderSyntaxTokens(tokenizeConfigLine(line, configFormat))}
            </pre>
          </div>
        ))}
      </div>
    </div>
  );
}
