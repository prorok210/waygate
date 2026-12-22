import { useState } from 'react';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderFieldDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron } from '@/common/ui';
import { useI18n } from '@/i18n';
import { ProviderFieldsSection } from '@/modules/providers';
import { validateProviderMetaEntry } from '../model/nodeValidation';
import { KeyValueMetaEditor } from './KeyValueMetaEditor';

export interface ProviderMetaFieldsEditorProps {
  idPrefix: string;
  label: string;
  provider?: ProviderDTO;
  descriptor?: ProviderDescriptorDTO;
  entries: Record<string, string>;
  embedded?: boolean;
  onChange: (next: Record<string, string>) => void;
}

function splitEntriesBySchema(
  entries: Record<string, string>,
  nodeFields: readonly ProviderFieldDTO[],
): { schemaEntries: Record<string, string>; customEntries: Record<string, string> } {
  const schemaKeys = new Set(nodeFields.map((f) => f.key));
  const schemaEntries: Record<string, string> = {};
  const customEntries: Record<string, string> = {};
  for (const [k, v] of Object.entries(entries)) {
    if (schemaKeys.has(k)) {
      schemaEntries[k] = v;
    } else {
      customEntries[k] = v;
    }
  }
  return { schemaEntries, customEntries };
}

const DISCLOSURE_LINK_CLASS =
  'inline-flex w-fit items-center gap-1.5 rounded-sm py-0.5 text-[0.75rem] font-medium text-fg-secondary transition-colors hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring';

export function ProviderMetaFieldsEditor({
  idPrefix,
  label,
  provider,
  descriptor,
  entries,
  embedded = false,
  onChange,
}: ProviderMetaFieldsEditorProps) {
  const { t } = useI18n();
  const nodeFields = descriptor?.node_fields ?? [];
  const { schemaEntries, customEntries } = splitEntriesBySchema(entries, nodeFields);
  const customCount = Object.keys(customEntries).length;
  const isBuiltin = descriptor?.source === 'builtin';
  const showCustomMetaSection = !isBuiltin || customCount > 0;

  const [customOpen, setCustomOpen] = useState(() => customCount > 0);

  if (nodeFields.length === 0) {
    if (isBuiltin && customCount === 0) {
      return null;
    }
    return (
      <KeyValueMetaEditor
        idPrefix={idPrefix}
        label={label}
        entries={entries}
        onChange={onChange}
        helperText={descriptor ? t('nodes.addDrawer.metaSchemaEmptyHelper') : undefined}
      />
    );
  }

  const fieldErrors: Record<string, string> = {};
  for (const field of nodeFields) {
    const val = schemaEntries[field.key];
    if (val !== undefined && val !== '') {
      const err = validateProviderMetaEntry(field.key, val);
      if (err) fieldErrors[field.key] = err;
    }
  }

  const handleFieldChange = (key: string, nextVal: string) => {
    const next = { ...entries };
    if (nextVal === '') {
      delete next[key];
    } else {
      next[key] = nextVal;
    }
    onChange(next);
  };

  const handleCustomChange = (nextCustom: Record<string, string>) => {
    const schemaKeys = new Set(nodeFields.map((f) => f.key));
    const filteredCustom: Record<string, string> = {};
    for (const [k, v] of Object.entries(nextCustom)) {
      if (!schemaKeys.has(k)) {
        filteredCustom[k] = v;
      }
    }
    onChange({
      ...schemaEntries,
      ...filteredCustom,
    });
  };

  const providerCaption = descriptor
    ? `${descriptor.display_name} (${descriptor.kind})`
    : provider
      ? `${provider.name} (${provider.kind})`
      : null;

  const content = (
    <>
      <ProviderFieldsSection
        key={`${descriptor?.kind ?? provider?.kind ?? 'typed'}-${idPrefix}`}
        fields={nodeFields}
        idPrefix={idPrefix}
        values={schemaEntries}
        errors={fieldErrors}
        onChange={handleFieldChange}
      />

      {showCustomMetaSection ? (
        <div className="flex flex-col gap-2 border-t border-line-hairline pt-2.5">
          <button
            type="button"
            aria-expanded={customOpen}
            onClick={() => setCustomOpen((prev) => !prev)}
            className={DISCLOSURE_LINK_CLASS}
          >
            <Chevron
              size={14}
              className={cn('transition-transform duration-150 ease-out', customOpen && 'rotate-180')}
            />
            <span>{t('nodes.addDrawer.metaCustomToggle', { count: customCount })}</span>
          </button>

          {customOpen ? (
            <KeyValueMetaEditor
              idPrefix={`${idPrefix}-custom`}
              label={t('nodes.addDrawer.metaCustomLabel')}
              entries={customEntries}
              onChange={handleCustomChange}
              maxEntries={Math.max(1, 32 - Object.keys(schemaEntries).length)}
            />
          ) : null}
        </div>
      ) : null}
    </>
  );

  if (embedded) {
    return <div className="flex flex-col gap-3">{content}</div>;
  }

  return (
    <div className="flex flex-col gap-3 rounded-md border border-line-hairline bg-surface p-3.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-table text-fg">{label}</span>
        {providerCaption ? (
          <span translate="no" className="type-mono-sm text-fg-muted">
            {providerCaption}
          </span>
        ) : null}
      </div>
      {content}
    </div>
  );
}
