import { useState } from 'react';
import { Button, CloseIcon, InlineAlertBanner, Plus, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { validateProviderMetaEntry } from '../model/nodeValidation';

export interface KeyValueMetaEditorProps {
  idPrefix: string;
  label: string;
  entries: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  helperText?: string;
  maxEntries?: number;
}

export function KeyValueMetaEditor({
  idPrefix,
  label,
  entries,
  onChange,
  helperText,
  maxEntries = 32,
}: KeyValueMetaEditorProps) {
  const { t } = useI18n();
  const [newKey, setNewKey] = useState('');
  const [newValue, setNewValue] = useState('');
  const [entryError, setEntryError] = useState<string | null>(null);

  const pairs = Object.entries(entries);
  const resolvedHelper = helperText ?? t('nodes.addDrawer.metaDefaultHelper');

  const handleAdd = () => {
    const trimmedKey = newKey.trim();
    const validationErr = validateProviderMetaEntry(trimmedKey, newValue);
    if (validationErr) {
      setEntryError(validationErr);
      return;
    }
    if (pairs.length >= maxEntries && !(trimmedKey in entries)) {
      setEntryError(t('nodes.addDrawer.maxMetaError', { max: maxEntries }));
      return;
    }
    setEntryError(null);
    onChange({
      ...entries,
      [trimmedKey]: newValue.trim(),
    });
    setNewKey('');
    setNewValue('');
  };

  const handleRemove = (key: string) => {
    const next = { ...entries };
    delete next[key];
    onChange(next);
  };

  const handleValueUpdate = (key: string, val: string) => {
    const validationErr = validateProviderMetaEntry(key, val);
    setEntryError(validationErr);
    onChange({
      ...entries,
      [key]: val,
    });
  };

  return (
    <div className="flex flex-col gap-2.5 rounded-md border border-line-hairline bg-surface p-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="type-table text-fg">{label}</span>
        <span className="type-mono-sm text-fg-muted">
          {pairs.length}/{maxEntries}
        </span>
      </div>
      <p className="type-meta text-fg-secondary">{resolvedHelper}</p>

      {pairs.length > 0 ? (
        <div className="flex flex-col gap-2">
          {pairs.map(([k, v]) => (
            <div key={k} className="flex items-center gap-2">
              <span
                translate="no"
                className="type-mono-sm min-w-[120px] shrink-0 rounded-sm border border-line-hairline bg-input px-2.5 py-2 text-syntax-key"
              >
                {k}
              </span>
              <TextInput
                id={`${idPrefix}-val-${k}`}
                aria-label={t('nodes.addDrawer.valueForMetaAria', { key: k })}
                monospace
                value={v}
                onChange={(e) => handleValueUpdate(k, e.target.value)}
                hasError={Boolean(validateProviderMetaEntry(k, v))}
              />
              <Button
                variant="icon-only"
                size="sm"
                aria-label={t('nodes.addDrawer.removeMetaAria', { key: k })}
                onClick={() => handleRemove(k)}
              >
                <CloseIcon size={14} />
              </Button>
            </div>
          ))}
        </div>
      ) : null}

      <div className="flex flex-wrap items-center gap-2 pt-1">
        <TextInput
          id={`${idPrefix}-new-key`}
          aria-label={t('nodes.addDrawer.metaKeyAria', { label })}
          placeholder={t('nodes.addDrawer.metaKeyPlaceholder')}
          monospace
          value={newKey}
          onChange={(e) => {
            setNewKey(e.target.value);
            if (entryError) setEntryError(null);
          }}
          className="min-w-[130px] flex-1"
        />
        <TextInput
          id={`${idPrefix}-new-value`}
          aria-label={t('nodes.addDrawer.metaValueAria', { label })}
          placeholder={t('nodes.addDrawer.metaValuePlaceholder')}
          monospace
          value={newValue}
          onChange={(e) => {
            setNewValue(e.target.value);
            if (entryError) setEntryError(null);
          }}
          className="min-w-[140px] flex-1"
        />
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Plus size={14} />}
          onClick={handleAdd}
          disabled={!newKey.trim()}
        >
          {t('nodes.addDrawer.addMetaBtn')}
        </Button>
      </div>

      {entryError ? <InlineAlertBanner severity="error" message={entryError} /> : null}
    </div>
  );
}
