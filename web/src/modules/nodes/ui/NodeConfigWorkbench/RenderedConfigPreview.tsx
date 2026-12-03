import { Button, Copy, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { tokenizeConfigLine } from '../../model/configSyntax';
import { renderSyntaxTokens } from './syntaxHighlight';

export interface RenderedConfigPreviewProps {
  text: string;
  configFormat: string;
  filename: string;
  secretsMasked: boolean;
  hasSyntaxError?: boolean;
  onCopy: () => void;
}

export function RenderedConfigPreview({
  text,
  configFormat,
  filename,
  secretsMasked,
  hasSyntaxError = false,
  onCopy,
}: RenderedConfigPreviewProps) {
  const { t } = useI18n();
  const isJson = configFormat === 'json';
  const lines = text ? text.split('\n') : [];

  return (
    <div className="flex min-w-0 flex-col overflow-hidden rounded-lg border border-line-hairline bg-input">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line-divider bg-surface px-4 py-2.5">
        <span className="type-table text-fg">
          {isJson
            ? t('nodes.workbench.renderedPreviewJsonTitle')
            : t('nodes.workbench.renderedPreviewCfgTitle', { filename })}
        </span>
        <div className="flex items-center gap-2">
          {secretsMasked ? (
            <span className="type-mono-sm rounded-sm bg-diff-redact px-2 py-0.5 text-warn">[REDACTED]</span>
          ) : null}
          <StatusBadge
            tone={hasSyntaxError ? 'crit' : 'ok'}
            label={
              hasSyntaxError
                ? t('nodes.workbench.invalidJson')
                : isJson
                  ? t('nodes.workbench.validJson')
                  : t('nodes.workbench.validCfg')
            }
            size="sm"
          />
          <Button variant="secondary" size="sm" leftIcon={<Copy size={13} />} onClick={onCopy}>
            {isJson ? t('nodes.workbench.copyJson') : t('nodes.workbench.copyCfg')}
          </Button>
        </div>
      </div>

      <div className="max-h-[540px] flex-1 overflow-auto py-3 font-mono text-[0.8125rem] leading-6">
        {lines.map((line, idx) => (
          <div key={idx} className="flex min-w-max items-baseline px-3">
            <span className="w-8 shrink-0 pr-3 text-right text-line-control select-none">
              {String(idx + 1).padStart(2, '0')}
            </span>
            <pre translate="no" className="m-0 whitespace-pre text-fg">
              {renderSyntaxTokens(tokenizeConfigLine(line, configFormat))}
            </pre>
          </div>
        ))}
      </div>

      <div className="border-t border-line-divider bg-surface/60 px-4 py-2">
        <span className="type-meta text-fg-muted">{t('nodes.workbench.renderedPreviewHint')}</span>
      </div>
    </div>
  );
}
