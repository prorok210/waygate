import { useState } from 'react';
import {
  Button,
  Check,
  Copy,
  FormField,
  InlineAlertBanner,
  Plus,
  Skeleton,
  TextInput,
  Trash,
  useToast,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useOptionalAuth } from '@/modules/auth';
import { useGeneralSettings } from '../hooks/useGeneralSettings';
import {
  type GeneralFieldErrorCode,
  parseManualMirrorUrlLines,
  validateSingleManualMirrorUrl,
} from '../model/settingsUtils';

export interface ExternalMirrorUrlsCardProps {
  onDirtyChange?: (dirty: boolean) => void;
}

function mapSingleUrlError(code: GeneralFieldErrorCode, t: ReturnType<typeof useI18n>['t']): string {
  switch (code) {
    case 'mirrorUrlLength':
      return t('settings.general.validation.mirrorUrlLength');
    case 'mirrorUrlProtocol':
      return t('settings.general.validation.mirrorUrlProtocol');
    case 'mirrorUrlOriginOnly':
      return t('settings.general.validation.mirrorUrlOriginOnly');
    case 'mirrorUrlDuplicate':
      return t('settings.general.validation.mirrorUrlDuplicate');
    case 'mirrorUrlsCount':
      return t('settings.general.validation.mirrorUrlsCount');
    default:
      return t('settings.general.validation.mirrorUrlInvalid');
  }
}

const noopDirty = () => {};

export function ExternalMirrorUrlsCard({ onDirtyChange }: ExternalMirrorUrlsCardProps) {
  const { t } = useI18n();
  const { canMutate } = useOptionalAuth();
  const { toast } = useToast();
  const state = useGeneralSettings(onDirtyChange ?? noopDirty);
  const [newUrlInput, setNewUrlInput] = useState('');
  const [inputError, setInputError] = useState<string | null>(null);
  const [copiedUrl, setCopiedUrl] = useState<string | null>(null);

  if (state.isLoading) {
    return (
      <div className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5">
        <Skeleton variant="text" className="w-56" />
        <Skeleton variant="card" className="h-24" />
      </div>
    );
  }

  const urls = parseManualMirrorUrlLines(state.form.sub_mirror_urls);

  const saveNextUrls = (nextUrls: string[]) => {
    state.submitGeneralWithOverride({ sub_mirror_urls: nextUrls.join('\n') });
  };

  const addRawCandidates = (rawText: string) => {
    const candidates = parseManualMirrorUrlLines(rawText);
    if (candidates.length === 0) {
      setInputError(t('settings.general.validation.mirrorUrlInvalid'));
      return;
    }

    const next = [...urls];
    for (const candidate of candidates) {
      const { canonical, error } = validateSingleManualMirrorUrl(candidate, next, state.form.sub_base_url);
      if (error || !canonical) {
        setInputError(mapSingleUrlError(error ?? 'mirrorUrlInvalid', t));
        return;
      }
      next.push(canonical);
    }
    setNewUrlInput('');
    setInputError(null);
    saveNextUrls(next);
  };

  const handleRemoveUrl = (target: string) => {
    setInputError(null);
    saveNextUrls(urls.filter((item) => item !== target));
  };

  const handleCopy = async (url: string) => {
    try {
      await navigator.clipboard?.writeText(url);
      setCopiedUrl(url);
      setTimeout(() => setCopiedUrl((cur) => (cur === url ? null : cur)), 1800);
    } catch {
      toast({ severity: 'error', title: t('mirrors.toasts.copyFailed') });
    }
  };

  return (
    <form
      data-testid="external-mirror-urls-card"
      className="waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6"
      onSubmit={(event) => {
        event.preventDefault();
        if (!canMutate) return;
        addRawCandidates(newUrlInput);
      }}
    >
      <div className="flex flex-col gap-1 border-b border-line-divider pb-4">
        <h3 className="type-heading-section text-fg">{t('mirrors.external.heading')}</h3>
        <p className="type-body text-fg-secondary">{t('mirrors.external.description')}</p>
      </div>

      {state.loadError ? (
        <InlineAlertBanner
          severity="error"
          code={state.loadError.code}
          message={state.loadError.message}
          action={{ label: t('settings.retry'), onClick: state.retryLoad }}
        />
      ) : null}

      {state.apiError ? (
        <InlineAlertBanner severity="error" code={state.apiError.code} message={state.apiError.message} />
      ) : null}

      {canMutate ? (
        <FormField
          id="mirrors-external-sub-mirror-urls"
          label={t('mirrors.external.addUrlLabel')}
          error={inputError ?? state.fieldErrors.sub_mirror_urls}
          helperText={t('mirrors.external.urlsHelper')}
        >
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <TextInput
              id="mirrors-external-sub-mirror-urls"
              name="external_sub_mirror_urls"
              type="url"
              spellCheck={false}
              monospace
              value={newUrlInput}
              onChange={(event) => {
                setNewUrlInput(event.target.value);
                if (inputError) setInputError(null);
              }}
              onPaste={(event) => {
                const pasted = event.clipboardData.getData('text');
                if (pasted.includes('\n')) {
                  event.preventDefault();
                  addRawCandidates(pasted);
                }
              }}
              placeholder={t('mirrors.external.urlsPlaceholder')}
              disabled={state.isSaving}
              hasError={Boolean(inputError ?? state.fieldErrors.sub_mirror_urls)}
              className="flex-1"
            />
            <Button
              type="submit"
              variant="primary"
              size="md"
              leftIcon={<Plus size={14} />}
              loading={state.isSaving}
              disabled={state.isSaving || !newUrlInput.trim()}
              data-testid="add-external-mirror-url-button"
            >
              {t('mirrors.external.addUrlButton')}
            </Button>
          </div>
        </FormField>
      ) : null}

      {urls.length > 0 ? (
        <div className="flex flex-col gap-2" data-testid="external-mirror-url-list">
          {urls.map((url) => {
            const isCopied = copiedUrl === url;
            return (
              <div
                key={url}
                data-testid="external-mirror-url-item"
                className="flex items-center justify-between gap-2 rounded-lg border border-line-hairline bg-input px-3 py-2"
              >
                <span translate="no" className="type-mono-sm min-w-0 break-all whitespace-normal text-fg">
                  {url}
                </span>
                <div className="flex shrink-0 items-center gap-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-label={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
                    onClick={() => void handleCopy(url)}
                  >
                    {isCopied ? <Check size={13} /> : <Copy size={13} />}
                  </Button>
                  {canMutate ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={state.isSaving}
                      aria-label={t('mirrors.external.removeUrlAria', { url })}
                      className="text-fg-secondary hover:text-crit"
                      onClick={() => handleRemoveUrl(url)}
                    >
                      <Trash size={14} />
                    </Button>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      ) : (
        <p className="type-meta text-fg-muted">{t('mirrors.external.emptyHint')}</p>
      )}
    </form>
  );
}
