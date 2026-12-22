import type { Schemas } from '@/api/types';
import { useI18n } from '@/i18n';
import { ConfigCodeEditor } from './ConfigCodeEditor';

export interface NodeCoreJsonEditorProps {
  configMode: Schemas['NodeConfigMode'];
  configFormat: string;
  isJson: boolean;
  editorText: string;
  jsonError: string | null;
  templateOverBudget: boolean;
  isTemplateEmpty: boolean;
  onEditorTextChange: (next: string) => void;
}

export function NodeCoreJsonEditor({
  configMode,
  configFormat,
  isJson,
  editorText,
  jsonError,
  templateOverBudget,
  isTemplateEmpty,
  onEditorTextChange,
}: NodeCoreJsonEditorProps) {
  const { t } = useI18n();

  const textareaId = 'workbench-template-editor';
  const ariaLabel = configMode === 'template' ? t('nodes.configModes.template') : t('nodes.configModes.raw');
  const placeholder =
    configMode === 'raw' ? t('nodes.workbench.rawPlaceholder') : t('nodes.workbench.templatePlaceholder');

  const hasInvalidJson = isJson && (Boolean(jsonError) || isTemplateEmpty);

  return (
    <div className="p-5">
      <ConfigCodeEditor
        id={textareaId}
        ariaLabel={ariaLabel}
        configFormat={configFormat}
        value={editorText}
        onChange={onEditorTextChange}
        placeholder={placeholder}
        hasError={templateOverBudget || hasInvalidJson}
      />
    </div>
  );
}
