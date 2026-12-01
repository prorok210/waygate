import { useState } from 'react';
import { Button, InlineAlertBanner, TextInput } from '../../components/ui';
import { CloseIcon, Plus } from '../../components/icons';
import { validateProviderMetaEntry } from './nodeValidation';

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
  helperText = 'Non-secret provider identifiers only (e.g. server_id, location, zone_id). Secret tokens are rejected.',
  maxEntries = 32,
}: KeyValueMetaEditorProps) {
  const [newKey, setNewKey] = useState('');
  const [newValue, setNewValue] = useState('');
  const [entryError, setEntryError] = useState<string | null>(null);

  const pairs = Object.entries(entries);

  const handleAdd = () => {
    const trimmedKey = newKey.trim();
    const validationErr = validateProviderMetaEntry(trimmedKey, newValue);
    if (validationErr) {
      setEntryError(validationErr);
      return;
    }
    if (pairs.length >= maxEntries && !(trimmedKey in entries)) {
      setEntryError(`Maximum of ${maxEntries} metadata entries reached.`);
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
    <div className="flex flex-col gap-2.5 rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="type-table text-[#F8FAFC]">{label}</span>
        <span className="type-mono-sm text-[#8B8FA3]">
          {pairs.length}/{maxEntries}
        </span>
      </div>
      <p className="type-meta text-[#A0A4B8]">{helperText}</p>

      {pairs.length > 0 ? (
        <div className="flex flex-col gap-2">
          {pairs.map(([k, v]) => (
            <div key={k} className="flex items-center gap-2">
              <span
                translate="no"
                className="type-mono-sm min-w-[120px] shrink-0 rounded-[8px] border border-white/10 bg-[#0D0D14] px-2.5 py-2 text-[#A5B4FC]"
              >
                {k}
              </span>
              <TextInput
                id={`${idPrefix}-val-${k}`}
                aria-label={`Value for ${k}`}
                monospace
                value={v}
                onChange={(e) => handleValueUpdate(k, e.target.value)}
                hasError={Boolean(validateProviderMetaEntry(k, v))}
              />
              <Button
                variant="icon-only"
                size="sm"
                aria-label={`Remove metadata ${k}`}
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
          aria-label={`${label} key`}
          placeholder="key (e.g. server_id)"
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
          aria-label={`${label} value`}
          placeholder="value (e.g. 12345)"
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
          Add
        </Button>
      </div>

      {entryError ? <InlineAlertBanner severity="error" message={entryError} /> : null}
    </div>
  );
}
