import type { Schemas } from '@/api/types';
import { FormField, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface GenericCoreFieldsSectionProps {
  coreSpec?: Schemas['CoreSpecDTO'];
  coreConfig: Record<string, unknown>;
  activeRawObjects: Record<string, string>;
  activeRawArrays: Record<string, string>;
  activeRawIntegers: Record<string, string>;
  objectFieldErrors: Record<string, string>;
  integerFieldErrors: Record<string, string>;
  onDriverFieldChange: (field: Schemas['CoreFieldMetadataDTO'], rawVal: unknown) => void;
  onObjectFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onStringArrayFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
  onIntegerFieldChange: (field: Schemas['CoreFieldMetadataDTO'], text: string) => void;
}

export function GenericCoreFieldsSection({
  coreSpec,
  coreConfig,
  activeRawObjects,
  activeRawArrays,
  activeRawIntegers,
  objectFieldErrors,
  integerFieldErrors,
  onDriverFieldChange,
  onObjectFieldChange,
  onStringArrayFieldChange,
  onIntegerFieldChange,
}: GenericCoreFieldsSectionProps) {
  const { t } = useI18n();
  const fields = coreSpec?.fields ?? [];

  if (fields.length === 0) {
    return (
      <div className="rounded-md border border-line-divider bg-input/60 p-4">
        <p className="type-meta text-fg-muted">{t('nodes.workbench.genericNoFields')}</p>
      </div>
    );
  }

  return (
    <section className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4">
      <div className="flex flex-col gap-0.5">
        <h4 className="type-header text-fg-secondary">{t('nodes.workbench.genericFieldsTitle')}</h4>
        <span className="type-meta text-fg-muted">{t('nodes.workbench.genericFieldsSubtitle')}</span>
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
        {fields.map((field) => {
          const val = coreConfig[field.name] ?? field.default ?? '';
          const fieldId = `core-field-${field.name}`;

          if (field.type === 'boolean') {
            return (
              <label
                key={field.name}
                htmlFor={fieldId}
                className="flex cursor-pointer items-center justify-between gap-2 rounded-md border border-line-hairline bg-input px-3 py-2.5"
              >
                <span className="flex flex-col">
                  <span className="type-table text-fg">{field.label}</span>
                  {field.description ? (
                    <span className="type-meta text-fg-muted">{field.description}</span>
                  ) : null}
                </span>
                <input
                  id={fieldId}
                  type="checkbox"
                  checked={Boolean(val)}
                  onChange={(e) => onDriverFieldChange(field, e.target.checked)}
                  className="size-4 accent-accent"
                />
              </label>
            );
          }

          if (field.options && field.options.length > 0) {
            return (
              <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
                <Select
                  id={fieldId}
                  value={String(val)}
                  onChange={(e) => onDriverFieldChange(field, e.target.value)}
                >
                  {field.options.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </Select>
              </FormField>
            );
          }

          if (field.type === 'object') {
            const rawObjStr =
              activeRawObjects[field.name] !== undefined
                ? activeRawObjects[field.name]!
                : val && typeof val === 'object' && !Array.isArray(val)
                  ? JSON.stringify(val)
                  : '';
            const objError = objectFieldErrors[field.name];
            return (
              <FormField
                key={field.name}
                id={fieldId}
                label={field.label}
                helperText={field.description}
                error={objError}
              >
                <TextInput
                  id={fieldId}
                  type="text"
                  monospace
                  hasError={Boolean(objError)}
                  value={rawObjStr}
                  onChange={(e) => onObjectFieldChange(field, e.target.value)}
                />
              </FormField>
            );
          }

          if (field.type === 'string_array') {
            const rawArrStr =
              activeRawArrays[field.name] !== undefined
                ? activeRawArrays[field.name]!
                : Array.isArray(val)
                  ? val.join(', ')
                  : typeof val === 'string'
                    ? val
                    : '';
            return (
              <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
                <TextInput
                  id={fieldId}
                  type="text"
                  monospace
                  value={rawArrStr}
                  onChange={(e) => onStringArrayFieldChange(field, e.target.value)}
                />
              </FormField>
            );
          }

          if (field.type === 'integer') {
            const rawIntStr =
              activeRawIntegers[field.name] !== undefined
                ? activeRawIntegers[field.name]!
                : val === undefined || val === null
                  ? ''
                  : String(val);
            const intError = integerFieldErrors[field.name];
            return (
              <FormField
                key={field.name}
                id={fieldId}
                label={field.label}
                helperText={field.description}
                error={intError}
              >
                <TextInput
                  id={fieldId}
                  type="text"
                  inputMode="numeric"
                  monospace
                  hasError={Boolean(intError)}
                  value={rawIntStr}
                  onChange={(e) => onIntegerFieldChange(field, e.target.value)}
                />
              </FormField>
            );
          }

          return (
            <FormField key={field.name} id={fieldId} label={field.label} helperText={field.description}>
              <TextInput
                id={fieldId}
                type="text"
                monospace
                value={String(val)}
                onChange={(e) => onDriverFieldChange(field, e.target.value)}
              />
            </FormField>
          );
        })}
      </div>
    </section>
  );
}
