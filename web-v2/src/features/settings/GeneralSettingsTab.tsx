import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, settingsApi } from '../../api/queries';
import type { GeneralSettingsDTO } from '../../api/types';
import { Button, FormField, InlineAlertBanner, Skeleton, TextInput, useToast } from '../../components/ui';
import { validateGeneralForm } from './settingsUtils';
import type { GeneralFormState } from './settingsUtils';

export interface GeneralSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

const DEFAULT_GENERAL_FORM: GeneralFormState = {
  profile_title: '',
  profile_update_hours: '12',
  sub_base_url: '',
  sub_prefix: '/sub',
};

function toFormState(dto: GeneralSettingsDTO): GeneralFormState {
  return {
    profile_title: dto.profile_title,
    profile_update_hours: String(dto.profile_update_hours),
    sub_base_url: dto.sub_base_url,
    sub_prefix: dto.sub_prefix,
  };
}

export function GeneralSettingsTab({ onDirtyChange }: GeneralSettingsTabProps) {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const generalQuery = useQuery({
    queryKey: queryKeys.settings.general(),
    queryFn: settingsApi.getGeneral,
  });

  const baseline = useMemo(
    () => (generalQuery.data ? toFormState(generalQuery.data) : null),
    [generalQuery.data],
  );

  const [draft, setDraft] = useState<GeneralFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof GeneralFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);

  const form = draft ?? baseline ?? DEFAULT_GENERAL_FORM;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.profile_title !== baseline.profile_title ||
      draft.profile_update_hours !== baseline.profile_update_hours ||
      draft.sub_base_url !== baseline.sub_base_url ||
      draft.sub_prefix !== baseline.sub_prefix),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof GeneralFormState>(key: K, value: GeneralFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_GENERAL_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const saveMutation = useMutation({
    mutationFn: settingsApi.updateGeneral,
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.settings.general(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      toast({
        severity: 'success',
        title: 'General settings saved',
        description: 'Subscription routing and profile metadata updated.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : 'Unable to save general settings.',
        });
      }
    },
  });

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const { errors, payload } = validateGeneralForm(form);
    setFieldErrors(errors);
    if (!payload) return;
    setApiError(null);
    saveMutation.mutate(payload);
  };

  const handleResetChanges = () => {
    setDraft(null);
    setFieldErrors({});
    setApiError(null);
  };

  if (generalQuery.isLoading && !generalQuery.data) {
    return (
      <div className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <Skeleton variant="text" width="220px" />
        <Skeleton variant="row" />
        <Skeleton variant="row" />
      </div>
    );
  }

  if (generalQuery.error && !generalQuery.data) {
    return (
      <InlineAlertBanner
        severity="error"
        code={generalQuery.error instanceof ApiError ? generalQuery.error.code : undefined}
        message={
          generalQuery.error instanceof ApiError
            ? generalQuery.error.error
            : 'Failed to load general settings.'
        }
        action={{ label: 'Retry', onClick: () => void generalQuery.refetch() }}
      />
    );
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4" noValidate>
      {generalQuery.data?.sub_base_url_placeholder ? (
        <InlineAlertBanner
          severity="warning"
          code="placeholder_url"
          message="Subscription base URL uses a placeholder. Set your public HTTPS origin such as https://sub.example.com or clear it for auto-detection."
        />
      ) : null}

      {apiError ? (
        <InlineAlertBanner severity="error" code={apiError.code} message={apiError.message} />
      ) : null}

      <section className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5">
        <div className="flex flex-col gap-1">
          <h2 className="type-heading-display text-[#F8FAFC]">General &amp; Subscription Routing</h2>
          <p className="type-body text-[#A0A4B8]">
            Configure client profile titles, refresh intervals, and the public subscription base URL.
          </p>
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <FormField
            id="general-profile-title"
            label="Profile Title"
            required
            error={fieldErrors.profile_title}
            helperText="Displayed in compatible client applications (1–128 characters)."
          >
            <TextInput
              id="general-profile-title"
              name="profile_title"
              value={form.profile_title}
              onChange={(event) => updateField('profile_title', event.target.value)}
              placeholder="Waygate VPN…"
              hasError={Boolean(fieldErrors.profile_title)}
            />
          </FormField>

          <FormField
            id="general-profile-update-hours"
            label="Profile Update Interval (Hours)"
            required
            error={fieldErrors.profile_update_hours}
            helperText="Suggested client refresh cadence (1–720 hours)."
          >
            <TextInput
              id="general-profile-update-hours"
              name="profile_update_hours"
              type="number"
              inputMode="numeric"
              min={1}
              max={720}
              value={form.profile_update_hours}
              onChange={(event) => updateField('profile_update_hours', event.target.value)}
              monospace
              hasError={Boolean(fieldErrors.profile_update_hours)}
            />
          </FormField>

          <FormField
            id="general-sub-base-url"
            label="Subscription Base URL"
            optional
            error={fieldErrors.sub_base_url}
            helperText="Public https:// origin (scheme + host only), or leave blank for request-host auto-detection."
          >
            <TextInput
              id="general-sub-base-url"
              name="sub_base_url"
              type="url"
              spellCheck={false}
              value={form.sub_base_url}
              onChange={(event) => updateField('sub_base_url', event.target.value)}
              placeholder="https://sub.example.com…"
              monospace
              hasError={Boolean(fieldErrors.sub_base_url)}
            />
          </FormField>

          <FormField
            id="general-sub-prefix"
            label="Subscription Path Prefix"
            required
            error={fieldErrors.sub_prefix}
            helperText="Route prefix mounted by the subscription listener (e.g. /sub)."
          >
            <TextInput
              id="general-sub-prefix"
              name="sub_prefix"
              spellCheck={false}
              value={form.sub_prefix}
              onChange={(event) => updateField('sub_prefix', event.target.value)}
              placeholder="/sub…"
              monospace
              hasError={Boolean(fieldErrors.sub_prefix)}
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-white/6 pt-4">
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
            Save General Settings
          </Button>
        </div>
      </section>
    </form>
  );
}
