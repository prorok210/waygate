import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, MAX_TEMPLATE_BYTES, getUtf8ByteLength } from '../../api/client';
import { queryKeys, settingsApi } from '../../api/queries';
import type { CoreSettingsDTO } from '../../api/types';
import {
  Button,
  FormField,
  InlineAlertBanner,
  Select,
  Skeleton,
  TextInput,
  Textarea,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import {
  FINGERPRINT_SUGGESTIONS,
  XHTTP_MODES,
  formatKiB,
  getBudgetTone,
  validateCoreForm,
} from './settingsUtils';
import type { CoreFormState } from './settingsUtils';

export interface CoreSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

const DEFAULT_CORE_FORM: CoreFormState = {
  default_fingerprint: 'firefox',
  xhttp_path: '/xhttp',
  xhttp_mode: 'stream-one',
  x_padding_bytes: '100-1000',
  clash_template: '',
  singbox_template: '',
  xray_json_template: '',
};

function toFormState(dto: CoreSettingsDTO): CoreFormState {
  return {
    default_fingerprint: dto.default_fingerprint,
    xhttp_path: dto.xhttp_path,
    xhttp_mode: dto.xhttp_mode,
    x_padding_bytes: dto.x_padding_bytes,
    clash_template: dto.clash_template,
    singbox_template: dto.singbox_template,
    xray_json_template: dto.xray_json_template,
  };
}

interface TemplateEditorCardProps {
  id: string;
  title: string;
  description: string;
  value: string;
  error?: string;
  placeholder: string;
  onChange: (value: string) => void;
}

function TemplateEditorCard({
  id,
  title,
  description,
  value,
  error,
  placeholder,
  onChange,
}: TemplateEditorCardProps) {
  const bytes = getUtf8ByteLength(value);
  const tone = getBudgetTone(bytes, MAX_TEMPLATE_BYTES);
  const counterColor =
    tone === 'over' ? 'text-[#F87171]' : tone === 'warn' ? 'text-[#FBBF24]' : 'text-[#8B8FA3]';

  return (
    <section className="waygate-card flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex flex-col gap-0.5">
          <h3 className="type-heading text-[#F8FAFC]">{title}</h3>
          <p className="type-meta text-[#A0A4B8]">{description}</p>
        </div>
        <span
          translate="no"
          className={cn(
            'type-mono-sm rounded-full border border-white/8 bg-[#0D0D14] px-2.5 py-1',
            counterColor,
          )}
        >
          {formatKiB(bytes)} / 256.0 KiB
        </span>
      </div>

      <FormField id={id} label={`${title} Source`} optional error={error}>
        <Textarea
          id={id}
          name={id}
          monospace
          rows={9}
          spellCheck={false}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          placeholder={placeholder}
          hasError={Boolean(error) || tone === 'over'}
        />
      </FormField>
    </section>
  );
}

export function CoreSettingsTab({ onDirtyChange }: CoreSettingsTabProps) {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const coreQuery = useQuery({
    queryKey: queryKeys.settings.core(),
    queryFn: settingsApi.getCore,
  });

  const baseline = useMemo(() => (coreQuery.data ? toFormState(coreQuery.data) : null), [coreQuery.data]);

  const [draft, setDraft] = useState<CoreFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof CoreFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);

  const form = draft ?? baseline ?? DEFAULT_CORE_FORM;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.default_fingerprint !== baseline.default_fingerprint ||
      draft.xhttp_path !== baseline.xhttp_path ||
      draft.xhttp_mode !== baseline.xhttp_mode ||
      draft.x_padding_bytes !== baseline.x_padding_bytes ||
      draft.clash_template !== baseline.clash_template ||
      draft.singbox_template !== baseline.singbox_template ||
      draft.xray_json_template !== baseline.xray_json_template),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof CoreFormState>(key: K, value: CoreFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_CORE_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const saveMutation = useMutation({
    mutationFn: settingsApi.updateCore,
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.settings.core(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      toast({
        severity: 'success',
        title: 'Core & templates saved',
        description: 'Defaults and client subscription templates validated and stored.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : 'Unable to save core settings.',
        });
      }
    },
  });

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const { errors, budgetBanner, payload } = validateCoreForm(form);
    setFieldErrors(errors);
    if (budgetBanner) {
      setApiError({ code: 'payload_too_large', message: budgetBanner });
      return;
    }
    if (!payload) {
      setApiError(null);
      return;
    }
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const handleResetChanges = () => {
    setDraft(null);
    setFieldErrors({});
    setApiError(null);
  };

  if (coreQuery.isLoading && !coreQuery.data) {
    return (
      <div className="flex flex-col gap-4">
        <Skeleton variant="card" />
        <Skeleton variant="card" />
      </div>
    );
  }

  if (coreQuery.error && !coreQuery.data) {
    return (
      <InlineAlertBanner
        severity="error"
        code={coreQuery.error instanceof ApiError ? coreQuery.error.code : undefined}
        message={
          coreQuery.error instanceof ApiError ? coreQuery.error.error : 'Failed to load core settings.'
        }
        action={{ label: 'Retry', onClick: () => void coreQuery.refetch() }}
      />
    );
  }

  const modeOptions = XHTTP_MODES.includes(form.xhttp_mode as (typeof XHTTP_MODES)[number])
    ? XHTTP_MODES
    : ([form.xhttp_mode, ...XHTTP_MODES].filter(Boolean) as string[]);

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
      {apiError ? (
        <InlineAlertBanner severity="error" code={apiError.code} message={apiError.message} />
      ) : null}

      <section className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <div className="flex flex-col gap-1">
          <h2 className="type-heading-display text-[#F8FAFC]">Core Transport Defaults</h2>
          <p className="type-body text-[#A0A4B8]">
            Global defaults applied when provisioning nodes and generating client subscriptions.
          </p>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField
            id="core-default-fingerprint"
            label="Default uTLS Fingerprint"
            error={fieldErrors.default_fingerprint}
            helperText="Leave blank to use firefox."
          >
            <>
              <TextInput
                id="core-default-fingerprint"
                name="default_fingerprint"
                list="waygate-fingerprint-options"
                spellCheck={false}
                value={form.default_fingerprint}
                onChange={(event) => updateField('default_fingerprint', event.target.value)}
                placeholder="firefox…"
                hasError={Boolean(fieldErrors.default_fingerprint)}
              />
              <datalist id="waygate-fingerprint-options">
                {FINGERPRINT_SUGGESTIONS.map((option) => (
                  <option key={option} value={option} />
                ))}
              </datalist>
            </>
          </FormField>

          <FormField
            id="core-xhttp-path"
            label="XHTTP Path"
            error={fieldErrors.xhttp_path}
            helperText='Must start with "/" (e.g. /xhttp).'
          >
            <TextInput
              id="core-xhttp-path"
              name="xhttp_path"
              monospace
              spellCheck={false}
              value={form.xhttp_path}
              onChange={(event) => updateField('xhttp_path', event.target.value)}
              placeholder="/xhttp…"
              hasError={Boolean(fieldErrors.xhttp_path)}
            />
          </FormField>

          <FormField id="core-xhttp-mode" label="XHTTP Mode" error={fieldErrors.xhttp_mode}>
            <Select
              id="core-xhttp-mode"
              name="xhttp_mode"
              value={form.xhttp_mode}
              onChange={(event) => updateField('xhttp_mode', event.target.value)}
              hasError={Boolean(fieldErrors.xhttp_mode)}
            >
              {modeOptions.map((mode) => (
                <option key={mode} value={mode}>
                  {mode}
                </option>
              ))}
            </Select>
          </FormField>

          <FormField
            id="core-x-padding-bytes"
            label="X-Padding Bytes"
            error={fieldErrors.x_padding_bytes}
            helperText="Length or range (e.g. 100-1000)."
          >
            <TextInput
              id="core-x-padding-bytes"
              name="x_padding_bytes"
              monospace
              spellCheck={false}
              value={form.x_padding_bytes}
              onChange={(event) => updateField('x_padding_bytes', event.target.value)}
              placeholder="100-1000…"
              hasError={Boolean(fieldErrors.x_padding_bytes)}
            />
          </FormField>
        </div>
      </section>

      <TemplateEditorCard
        id="core-clash-template"
        title="Clash YAML Template"
        description="Optional Go template override for Clash subscriptions (max 256 KiB)."
        value={form.clash_template}
        error={fieldErrors.clash_template}
        placeholder="Leave blank to use the built-in Clash template…"
        onChange={(value) => updateField('clash_template', value)}
      />

      <TemplateEditorCard
        id="core-singbox-template"
        title="sing-box JSON Template"
        description="Optional Go template override for sing-box client configs (max 256 KiB)."
        value={form.singbox_template}
        error={fieldErrors.singbox_template}
        placeholder="Leave blank to use the built-in sing-box template…"
        onChange={(value) => updateField('singbox_template', value)}
      />

      <TemplateEditorCard
        id="core-xray-json-template"
        title="Xray JSON Template"
        description="Optional Go template override for Xray client JSON exports (max 256 KiB)."
        value={form.xray_json_template}
        error={fieldErrors.xray_json_template}
        placeholder="Leave blank to use the built-in Xray JSON template…"
        onChange={(value) => updateField('xray_json_template', value)}
      />

      <div className="flex flex-wrap items-center justify-end gap-2">
        {isDirty ? (
          <Button
            variant="secondary"
            size="md"
            disabled={saveMutation.isPending}
            onClick={handleResetChanges}
          >
            Discard Changes
          </Button>
        ) : null}
        <Button type="submit" variant="primary" size="md" loading={saveMutation.isPending}>
          Save Core Settings
        </Button>
      </div>
    </form>
  );
}
