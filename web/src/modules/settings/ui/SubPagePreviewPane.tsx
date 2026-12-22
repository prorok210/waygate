import type { SubscriptionPagePreviewResponse } from '@/api/types';
import { cn } from '@/common/cn';
import { formatApiError } from '@/common/formatApiError';
import { InlineAlertBanner, SegmentedControl, Skeleton } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { PreviewViewport } from '../hooks/useSubPagePreview';
import { stripPreviewScripts } from '../model/stripPreviewScripts';

export interface SubPagePreviewPaneProps {
  preview: SubscriptionPagePreviewResponse | null;
  loading: boolean;
  error: { code?: string; message: string } | null;
  viewport: PreviewViewport;
  onViewportChange: (viewport: PreviewViewport) => void;
  stripBuiltinScripts?: boolean;
}

export function SubPagePreviewPane({
  preview,
  loading,
  error,
  viewport,
  onViewportChange,
  stripBuiltinScripts = true,
}: SubPagePreviewPaneProps) {
  const { t, lang } = useI18n();
  const formattedError = error ? formatApiError({ code: error.code, message: error.message, lang }) : null;
  const sanitizedPreviewHtml = preview?.html
    ? stripBuiltinScripts
      ? stripPreviewScripts(preview.html)
      : preview.html
    : '';

  return (
    <section className="waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-5 xl:col-span-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <h2 className="type-heading-display text-fg">{t('settings.subPage.previewHeading')}</h2>
          <p className="type-meta text-fg-secondary">{t('settings.subPage.previewDescription')}</p>
        </div>

        <SegmentedControl<PreviewViewport>
          value={viewport}
          onValueChange={onViewportChange}
          aria-label={t('settings.subPage.viewportAria')}
          size="sm"
          options={[
            { value: 'desktop', label: t('settings.subPage.viewportDesktop') },
            { value: 'mobile', label: t('settings.subPage.viewportMobile') },
          ]}
        />
      </div>

      {formattedError ? (
        <InlineAlertBanner
          severity="error"
          title={formattedError.title}
          code={formattedError.displayCode}
          message={formattedError.message}
          details={formattedError.details}
        />
      ) : null}

      <div className="flex min-h-[560px] flex-1 flex-col items-center overflow-x-auto rounded-md border border-line-hairline bg-input p-3">
        {loading ? (
          <Skeleton variant="chart" className="min-h-[560px] w-full flex-1" />
        ) : (
          <iframe
            sandbox=""
            title={t('settings.subPage.previewIframeTitle')}
            srcDoc={sanitizedPreviewHtml}
            data-viewport={viewport}
            className={cn(
              'min-h-[560px] flex-1 rounded-md border border-line-hairline bg-canvas',
              viewport === 'mobile' ? 'mx-auto w-[390px] max-w-full' : 'w-full',
            )}
          />
        )}
      </div>

      {preview?.csp ? (
        <div className="rounded-md border border-line-hairline bg-input px-3 py-2">
          <span className="type-header mr-2 text-fg-muted">{t('settings.subPage.cspLabel')}</span>
          <code translate="no" className="type-mono-sm break-all text-fg-secondary">
            {preview.csp}
          </code>
        </div>
      ) : null}
    </section>
  );
}
