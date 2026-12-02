import type { NodeConfigMode } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Copy, EyeOff, EyeOpen, InlineAlertBanner, StatusBadge, Textarea } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatByteBudget } from '../../model/configSyntax';
import { hasRedactedSecrets } from '../../model/nodeCoreModel';
import { RenderedConfigPreview } from './RenderedConfigPreview';

export interface NodeCoreJsonEditorProps {
  configMode: NodeConfigMode;
  isJson: boolean;
  configFormat: string;
  renderedFilename: string;
  editorText: string;
  jsonError: string | null;
  candidateText: string;
  secretsMasked: boolean;
  revealSecrets: boolean;
  templateBytes: number;
  maxTemplateBytes: number;
  templateOverBudget: boolean;
  isTemplateEmpty: boolean;
  onEditorTextChange: (next: string) => void;
  onFormatJson: () => void;
  onLoadFromRendered: () => void;
  onCopy: () => void;
  onToggleRevealSecrets?: () => void;
  showHeaderActions?: boolean;
}

export function NodeCoreJsonEditor({
  configMode,
  isJson,
  configFormat,
  renderedFilename,
  editorText,
  jsonError,
  candidateText,
  secretsMasked,
  revealSecrets,
  templateBytes,
  maxTemplateBytes,
  templateOverBudget,
  isTemplateEmpty,
  onEditorTextChange,
  onFormatJson,
  onLoadFromRendered,
  onCopy,
  onToggleRevealSecrets,
  showHeaderActions = false,
}: NodeCoreJsonEditorProps) {
  const { t } = useI18n();

  const textareaId = configMode === 'managed' ? 'workbench-json-editor' : 'workbench-template-editor';
  const label =
    configMode === 'managed'
      ? t('nodes.workbench.managedEditorLabel')
      : configMode === 'template'
        ? t('nodes.workbench.templateBufferLabel')
        : t('nodes.workbench.rawBufferLabel');

  const placeholder =
    configMode === 'raw' ? t('nodes.workbench.rawPlaceholder') : t('nodes.workbench.templatePlaceholder');

  const containsRedacted = hasRedactedSecrets(editorText);

  return (
    <div className="grid grid-cols-1 gap-4 p-4 xl:grid-cols-12">
      <div className="flex min-w-0 flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4 xl:col-span-7">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <label htmlFor={textareaId} className="type-table text-fg">
              {label}
            </label>
            {isJson ? (
              <span data-testid="node-core-json-status">
                <StatusBadge
                  tone={jsonError ? 'crit' : 'ok'}
                  label={jsonError ? t('nodes.workbench.invalidJson') : t('nodes.workbench.validJson')}
                  size="sm"
                />
              </span>
            ) : null}
            {containsRedacted ? (
              <span className="type-mono-sm rounded-sm bg-diff-redact px-2 py-0.5 text-warn">[REDACTED]</span>
            ) : null}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {isJson ? (
              <Button variant="secondary" size="sm" onClick={onFormatJson}>
                {t('nodes.workbench.formatJson')}
              </Button>
            ) : null}
            {configMode !== 'managed' && candidateText ? (
              <Button variant="secondary" size="sm" onClick={onLoadFromRendered}>
                {t('nodes.workbench.loadFromRendered')}
              </Button>
            ) : null}
            {showHeaderActions && onToggleRevealSecrets ? (
              <Button
                variant="secondary"
                size="sm"
                leftIcon={revealSecrets ? <EyeOff size={13} /> : <EyeOpen size={13} />}
                onClick={onToggleRevealSecrets}
              >
                {revealSecrets ? t('nodes.workbench.maskSecrets') : t('nodes.workbench.revealSecrets')}
              </Button>
            ) : null}
            {showHeaderActions ? (
              <Button variant="ghost" size="sm" leftIcon={<Copy size={13} />} onClick={onCopy}>
                {t('nodes.workbench.copy')}
              </Button>
            ) : null}
          </div>
        </div>

        {configMode !== 'managed' ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="type-meta text-warn md:hidden">{t('nodes.workbench.narrowViewportCaution')}</p>
            <span className={cn('type-mono-sm', templateOverBudget ? 'text-crit' : 'text-ok')}>
              {t('nodes.workbench.templateBudgetLabel', {
                budget: formatByteBudget(templateBytes, maxTemplateBytes),
              })}
            </span>
          </div>
        ) : null}

        <Textarea
          id={textareaId}
          monospace
          rows={14}
          spellCheck={false}
          hasError={
            templateOverBudget || isTemplateEmpty || Boolean(isJson && jsonError && configMode === 'managed')
          }
          value={editorText}
          onChange={(e) => onEditorTextChange(e.target.value)}
          placeholder={placeholder}
          className="font-mono text-[0.8125rem] leading-relaxed"
        />

        {isJson && jsonError ? (
          <InlineAlertBanner severity="error" code="INVALID_JSON" message={jsonError} />
        ) : null}
      </div>

      <div className="min-w-0 xl:col-span-5">
        <RenderedConfigPreview
          text={candidateText}
          configFormat={configFormat}
          filename={renderedFilename}
          secretsMasked={secretsMasked}
          hasSyntaxError={Boolean(isJson && jsonError)}
          onCopy={onCopy}
        />
      </div>
    </div>
  );
}
