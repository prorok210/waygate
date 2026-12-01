import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, MAX_TEMPLATE_BYTES, getUtf8ByteLength } from '../../api/client';
import { queryKeys, settingsApi } from '../../api/queries';
import type {
  SubPageAppId,
  SubscriptionPagePreviewResponse,
  SubscriptionPageSettingsDTO,
} from '../../api/types';
import {
  Button,
  ConfirmDialog,
  FormField,
  InlineAlertBanner,
  Select,
  Skeleton,
  TextInput,
  Textarea,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';
import { SUB_PAGE_APPS, formatKiB, getBudgetTone, validateSubPageForm } from './settingsUtils';
import type { SubPageFormState } from './settingsUtils';

export interface SubPageSettingsTabProps {
  onDirtyChange: (dirty: boolean) => void;
}

const DEFAULT_SUBPAGE_FORM: SubPageFormState = {
  title: '',
  subtitle: '',
  announcement: '',
  support_url: '',
  default_lang: 'en',
  default_theme: 'system',
  enabled_apps: SUB_PAGE_APPS.map((app) => app.id),
  custom_template_enabled: false,
  custom_template_html: '',
};

function toFormState(dto: SubscriptionPageSettingsDTO): SubPageFormState {
  return {
    title: dto.title,
    subtitle: dto.subtitle,
    announcement: dto.announcement,
    support_url: dto.support_url,
    default_lang: dto.default_lang,
    default_theme: dto.default_theme,
    enabled_apps: [...dto.enabled_apps],
    custom_template_enabled: dto.custom_template_enabled,
    custom_template_html: dto.custom_template_html,
  };
}

function areArraysEqual(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  return a.every((val, idx) => val === b[idx]);
}

export function SubPageSettingsTab({ onDirtyChange }: SubPageSettingsTabProps) {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const subPageQuery = useQuery({
    queryKey: queryKeys.settings.subscriptionPage(),
    queryFn: settingsApi.getSubPage,
  });

  const initialPreviewQuery = useQuery({
    queryKey: ['settings', 'subscription-page', 'initial-preview'] as const,
    queryFn: () => settingsApi.previewSubPage({}),
    enabled: Boolean(subPageQuery.data),
  });

  const baseline = useMemo(
    () => (subPageQuery.data ? toFormState(subPageQuery.data) : null),
    [subPageQuery.data],
  );

  const [draft, setDraft] = useState<SubPageFormState | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Partial<Record<keyof SubPageFormState, string>>>({});
  const [apiError, setApiError] = useState<{ code?: string; message: string } | null>(null);

  const [manualPreview, setManualPreview] = useState<SubscriptionPagePreviewResponse | null>(null);
  const [previewError, setPreviewError] = useState<{ code?: string; message: string } | null>(null);
  const [viewport, setViewport] = useState<'desktop' | 'mobile'>('desktop');
  const [resetDialogOpen, setResetDialogOpen] = useState(false);

  const form = draft ?? baseline ?? DEFAULT_SUBPAGE_FORM;
  const preview = manualPreview ?? initialPreviewQuery.data ?? null;

  const isDirty = Boolean(
    draft &&
    baseline &&
    (draft.title !== baseline.title ||
      draft.subtitle !== baseline.subtitle ||
      draft.announcement !== baseline.announcement ||
      draft.support_url !== baseline.support_url ||
      draft.default_lang !== baseline.default_lang ||
      draft.default_theme !== baseline.default_theme ||
      !areArraysEqual(draft.enabled_apps, baseline.enabled_apps) ||
      draft.custom_template_enabled !== baseline.custom_template_enabled ||
      draft.custom_template_html !== baseline.custom_template_html),
  );

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const updateField = <K extends keyof SubPageFormState>(key: K, value: SubPageFormState[K]) => {
    setDraft((prev) => ({ ...(prev ?? baseline ?? DEFAULT_SUBPAGE_FORM), [key]: value }));
    if (fieldErrors[key]) {
      setFieldErrors((prev) => ({ ...prev, [key]: undefined }));
    }
  };

  const previewMutation = useMutation({
    mutationFn: settingsApi.previewSubPage,
    onSuccess: (res) => {
      setManualPreview(res);
      setPreviewError(null);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (
          err.status === 400 &&
          (form.custom_template_enabled || form.custom_template_html.trim().length > 0)
        ) {
          setFieldErrors((prev) => ({ ...prev, custom_template_html: err.error }));
        }
        setPreviewError({ code: err.code, message: err.error });
        return;
      }
      setPreviewError({
        message: err instanceof Error ? err.message : 'Unable to render subscription page preview.',
      });
    },
  });

  const saveMutation = useMutation({
    mutationFn: settingsApi.updateSubPage,
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.settings.subscriptionPage(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      previewMutation.mutate({});
      toast({
        severity: 'success',
        title: 'Subscription page saved',
        description: 'Public landing page configuration updated.',
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (
          err.status === 400 &&
          (form.custom_template_enabled || form.custom_template_html.trim().length > 0)
        ) {
          setFieldErrors((prev) => ({ ...prev, custom_template_html: err.error }));
        }
        setApiError({ code: err.code, message: err.error });
      } else {
        setApiError({
          message: err instanceof Error ? err.message : 'Unable to save subscription page settings.',
        });
      }
    },
  });

  const resetMutation = useMutation({
    mutationFn: settingsApi.resetSubPage,
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.settings.subscriptionPage(), updated);
      setDraft(null);
      setFieldErrors({});
      setApiError(null);
      setResetDialogOpen(false);
      previewMutation.mutate({});
      toast({
        severity: 'success',
        title: 'Subscription page reset',
        description: 'Settings restored to built-in defaults.',
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Failed to reset subscription page settings.';
      setApiError({
        code: err instanceof ApiError ? err.code : undefined,
        message: msg,
      });
      setResetDialogOpen(false);
    },
  });

  const handleToggleApp = (appId: SubPageAppId) => {
    const exists = form.enabled_apps.includes(appId);
    const nextApps = exists
      ? form.enabled_apps.filter((item) => item !== appId)
      : [...form.enabled_apps, appId];
    updateField('enabled_apps', nextApps);
  };

  const handleRefreshPreview = () => {
    const { errors, payload } = validateSubPageForm(form);
    setFieldErrors(errors);
    if (!payload) return;
    setPreviewError(null);
    previewMutation.mutate(payload);
  };

  const handleSave = (event: React.FormEvent) => {
    event.preventDefault();
    const { errors, payload } = validateSubPageForm(form);
    setFieldErrors(errors);
    if (!payload) return;
    setApiError(null);
    saveMutation.mutate(payload);
  };

  if (subPageQuery.isLoading && !subPageQuery.data) {
    return (
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <Skeleton variant="chart" className="xl:col-span-6" />
        <Skeleton variant="chart" className="xl:col-span-6" />
      </div>
    );
  }

  if (subPageQuery.error && !subPageQuery.data) {
    return (
      <InlineAlertBanner
        severity="error"
        code={subPageQuery.error instanceof ApiError ? subPageQuery.error.code : undefined}
        message={
          subPageQuery.error instanceof ApiError
            ? subPageQuery.error.error
            : 'Failed to load subscription page settings.'
        }
        action={{ label: 'Retry', onClick: () => void subPageQuery.refetch() }}
      />
    );
  }

  const templateBytes = getUtf8ByteLength(form.custom_template_html);
  const templateTone = getBudgetTone(templateBytes, MAX_TEMPLATE_BYTES);
  const counterColor =
    templateTone === 'over'
      ? 'text-[#F87171]'
      : templateTone === 'warn'
        ? 'text-[#FBBF24]'
        : 'text-[#8B8FA3]';

  const activePreviewError =
    previewError ??
    (initialPreviewQuery.error instanceof ApiError
      ? { code: initialPreviewQuery.error.code, message: initialPreviewQuery.error.error }
      : initialPreviewQuery.error
        ? { message: 'Unable to load initial preview.' }
        : null);

  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
      <form
        onSubmit={handleSave}
        noValidate
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5 xl:col-span-6"
      >
        <div className="flex flex-col gap-1">
          <h2 className="type-heading-display text-[#F8FAFC]">Subscription Landing Page</h2>
          <p className="type-body text-[#A0A4B8]">
            Customize branding, client app download cards, or an HTML template for user subscription pages.
          </p>
        </div>

        {subPageQuery.data?.using_template_file ? (
          <InlineAlertBanner
            severity="info"
            message="External template file is active on disk; custom template overrides apply when enabled."
          />
        ) : null}

        {apiError ? (
          <InlineAlertBanner severity="error" code={apiError.code} message={apiError.message} />
        ) : null}

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="subpage-title" label="Page Title" error={fieldErrors.title}>
            <TextInput
              id="subpage-title"
              name="title"
              value={form.title}
              onChange={(event) => updateField('title', event.target.value)}
              placeholder="Waygate Access…"
              hasError={Boolean(fieldErrors.title)}
            />
          </FormField>

          <FormField id="subpage-subtitle" label="Subtitle" optional error={fieldErrors.subtitle}>
            <TextInput
              id="subpage-subtitle"
              name="subtitle"
              value={form.subtitle}
              onChange={(event) => updateField('subtitle', event.target.value)}
              placeholder="Encrypted client configuration…"
              hasError={Boolean(fieldErrors.subtitle)}
            />
          </FormField>
        </div>

        <FormField
          id="subpage-announcement"
          label="Announcement Banner"
          optional
          error={fieldErrors.announcement}
          helperText="Single-line notice shown at the top of the subscription page."
        >
          <TextInput
            id="subpage-announcement"
            name="announcement"
            value={form.announcement}
            onChange={(event) => updateField('announcement', event.target.value)}
            placeholder="Scheduled maintenance Sunday 02:00 UTC…"
            hasError={Boolean(fieldErrors.announcement)}
          />
        </FormField>

        <FormField
          id="subpage-support-url"
          label="Support URL"
          optional
          error={fieldErrors.support_url}
          helperText="Accepted schemes: https://, http://, or tg://."
        >
          <TextInput
            id="subpage-support-url"
            name="support_url"
            type="url"
            spellCheck={false}
            value={form.support_url}
            onChange={(event) => updateField('support_url', event.target.value)}
            placeholder="https://support.example.com…"
            monospace
            hasError={Boolean(fieldErrors.support_url)}
          />
        </FormField>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <FormField id="subpage-default-lang" label="Default Language">
            <Select
              id="subpage-default-lang"
              name="default_lang"
              value={form.default_lang}
              onChange={(event) => updateField('default_lang', event.target.value as 'en' | 'ru')}
            >
              <option value="en">English (en)</option>
              <option value="ru">Russian (ru)</option>
            </Select>
          </FormField>

          <FormField id="subpage-default-theme" label="Default Theme">
            <Select
              id="subpage-default-theme"
              name="default_theme"
              value={form.default_theme}
              onChange={(event) =>
                updateField('default_theme', event.target.value as 'system' | 'dark' | 'light')
              }
            >
              <option value="system">System</option>
              <option value="dark">Dark</option>
              <option value="light">Light</option>
            </Select>
          </FormField>
        </div>

        <fieldset className="flex flex-col gap-2 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5">
          <legend className="type-table px-1 text-[#F8FAFC]">Enabled Client Apps</legend>
          <p className="type-meta text-[#8B8FA3]">
            Leaving all apps unchecked restores all 6 supported client apps on save.
          </p>
          <div className="mt-1 grid grid-cols-2 gap-2 sm:grid-cols-3">
            {SUB_PAGE_APPS.map((app) => {
              const checked = form.enabled_apps.includes(app.id);
              return (
                <label
                  key={app.id}
                  className="waygate-touch-target flex cursor-pointer items-center gap-2 rounded-[8px] border border-white/6 bg-[#111118] px-2.5 py-2 hover:border-white/14"
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => handleToggleApp(app.id)}
                    className="size-4 shrink-0 accent-[#7B61FF]"
                  />
                  <span className="type-table text-[#F8FAFC]">{app.label}</span>
                </label>
              );
            })}
          </div>
        </fieldset>

        <div className="flex flex-col gap-3 rounded-[12px] border border-white/8 bg-[#0D0D14] p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label className="waygate-touch-target flex cursor-pointer items-center gap-2.5">
              <input
                type="checkbox"
                checked={form.custom_template_enabled}
                onChange={(event) => {
                  const enabled = event.target.checked;
                  updateField('custom_template_enabled', enabled);
                  if (!enabled && fieldErrors.custom_template_html) {
                    setFieldErrors((prev) => ({ ...prev, custom_template_html: undefined }));
                  }
                }}
                className="size-4 shrink-0 accent-[#7B61FF]"
              />
              <span className="type-table text-[#F8FAFC]">Enable Custom HTML Template</span>
            </label>

            <span
              translate="no"
              className={cn(
                'type-mono-sm rounded-full border border-white/8 bg-[#111118] px-2.5 py-0.5',
                counterColor,
              )}
            >
              {formatKiB(templateBytes)} / 256.0 KiB
            </span>
          </div>

          <FormField
            id="subpage-custom-html"
            label="Custom Go HTML Template"
            optional={!form.custom_template_enabled}
            required={form.custom_template_enabled}
            error={fieldErrors.custom_template_html}
            helperText="Sanitized server-side; scripts, inline event handlers, and javascript: URIs are rejected."
          >
            <Textarea
              id="subpage-custom-html"
              name="custom_template_html"
              monospace
              rows={8}
              spellCheck={false}
              value={form.custom_template_html}
              onChange={(event) => updateField('custom_template_html', event.target.value)}
              placeholder="<!DOCTYPE html><html><body>…</body></html>"
              hasError={Boolean(fieldErrors.custom_template_html) || templateTone === 'over'}
            />
          </FormField>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/6 pt-4">
          <Button
            variant="danger-outline"
            size="md"
            disabled={saveMutation.isPending || resetMutation.isPending}
            onClick={() => setResetDialogOpen(true)}
          >
            Reset to Defaults
          </Button>

          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="md"
              loading={previewMutation.isPending}
              onClick={handleRefreshPreview}
            >
              Refresh Preview
            </Button>
            <Button type="submit" variant="primary" size="md" loading={saveMutation.isPending}>
              Save Page Settings
            </Button>
          </div>
        </div>
      </form>

      <section className="waygate-card flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-5 xl:col-span-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-col gap-0.5">
            <h2 className="type-heading-display text-[#F8FAFC]">Sandboxed Live Preview</h2>
            <p className="type-meta text-[#A0A4B8]">
              Rendered with empty iframe sandbox isolation and zero script privileges.
            </p>
          </div>

          <div
            role="radiogroup"
            aria-label="Preview viewport width"
            className="inline-flex items-center gap-1 rounded-full border border-white/8 bg-[#0E0E15] p-1"
          >
            <button
              type="button"
              role="radio"
              aria-checked={viewport === 'desktop'}
              onClick={() => setViewport('desktop')}
              className={cn(
                'waygate-touch-target inline-flex h-7 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap',
                viewport === 'desktop'
                  ? 'waygate-pill-active border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              Desktop (100%)
            </button>
            <button
              type="button"
              role="radio"
              aria-checked={viewport === 'mobile'}
              onClick={() => setViewport('mobile')}
              className={cn(
                'waygate-touch-target inline-flex h-7 items-center rounded-full border px-3 text-[0.75rem] font-medium whitespace-nowrap',
                viewport === 'mobile'
                  ? 'waygate-pill-active border-[#9D86FF]/35 text-[#F8FAFC]'
                  : 'border-transparent text-[#A0A4B8] hover:text-[#F8FAFC]',
              )}
            >
              Mobile (390px)
            </button>
          </div>
        </div>

        {activePreviewError ? (
          <InlineAlertBanner
            severity="error"
            code={activePreviewError.code}
            message={activePreviewError.message}
          />
        ) : null}

        <div className="flex min-h-[520px] flex-1 flex-col items-center justify-start overflow-x-auto rounded-[12px] border border-white/8 bg-[#0D0D14] p-3">
          {(previewMutation.isPending || initialPreviewQuery.isLoading) && !preview ? (
            <Skeleton variant="chart" className="h-[480px] w-full" />
          ) : (
            <iframe
              sandbox=""
              title="Subscription landing page preview"
              srcDoc={preview?.html ?? ''}
              data-viewport={viewport}
              className={cn(
                'h-[520px] rounded-[12px] border border-white/10 bg-white transition-[width] duration-150 ease-out',
                viewport === 'mobile' ? 'mx-auto w-[390px] max-w-full' : 'w-full',
              )}
            />
          )}
        </div>

        {preview?.csp ? (
          <div className="rounded-[12px] border border-white/8 bg-[#0D0D14] px-3 py-2">
            <span className="type-header mr-2 text-[#8B8FA3]">CSP</span>
            <code translate="no" className="type-mono-sm break-all text-[#A0A4B8]">
              {preview.csp}
            </code>
          </div>
        ) : null}
      </section>

      <ConfirmDialog
        open={resetDialogOpen}
        onOpenChange={setResetDialogOpen}
        variant="destructive"
        title="Reset Subscription Page to Defaults"
        description="Discard any customized branding, enabled app selection, and custom HTML template, restoring Waygate defaults?"
        confirmLabel="Reset to Defaults"
        loading={resetMutation.isPending}
        onConfirm={async () => {
          await resetMutation.mutateAsync();
        }}
      />
    </div>
  );
}
