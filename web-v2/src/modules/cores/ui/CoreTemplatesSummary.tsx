import { Link } from 'react-router-dom';
import type { CoreSettingsDTO } from '@/api/types';
import { ArrowUpRight, InsetMiniTile, Skeleton, StatusBadge } from '@/common/ui';
import { useI18n } from '@/i18n';
import { summarizeClientTemplates } from '../model/coreSummary';

export interface CoreTemplatesSummaryProps {
  coreSettings: CoreSettingsDTO | null | undefined;
  loading: boolean;
}

export function CoreTemplatesSummary({ coreSettings, loading }: CoreTemplatesSummaryProps) {
  const { t } = useI18n();
  const templates = summarizeClientTemplates(coreSettings);

  const templateCopy = {
    clash: {
      title: t('cores.templateClashTitle'),
      customDesc: t('cores.templateClashCustomDesc'),
      defaultDesc: t('cores.templateClashDefaultDesc'),
    },
    singbox: {
      title: t('cores.templateSingboxTitle'),
      customDesc: t('cores.templateSingboxCustomDesc'),
      defaultDesc: t('cores.templateSingboxDefaultDesc'),
    },
    xray: {
      title: t('cores.templateXrayTitle'),
      customDesc: t('cores.templateXrayCustomDesc'),
      defaultDesc: t('cores.templateXrayDefaultDesc'),
    },
  } as const;

  return (
    <section
      aria-label={t('cores.templatesTitle')}
      className="waygate-card flex flex-col gap-4 rounded-lg border border-line-hairline bg-surface p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="type-heading text-fg">{t('cores.templatesTitle')}</h2>
        <Link
          to="/settings?tab=core"
          className="waygate-touch-target inline-flex h-8 items-center gap-1.5 rounded-full border border-btn-secondary-border bg-btn-secondary-bg px-3.5 text-[0.75rem] font-medium text-btn-secondary-text transition-[background-color,border-color] duration-150 hover:border-line-control-hover hover:bg-elevated-hover"
        >
          <span>{t('cores.editInSettings')}</span>
          <ArrowUpRight size={13} />
        </Link>
      </div>

      {loading ? (
        <Skeleton variant="card" />
      ) : (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <InsetMiniTile
              label={t('cores.defaultFingerprint')}
              value={coreSettings?.default_fingerprint || 'firefox'}
            />
            <InsetMiniTile label={t('cores.xhttpPath')} value={coreSettings?.xhttp_path || '/xhttp'} />
            <InsetMiniTile label={t('cores.xhttpMode')} value={coreSettings?.xhttp_mode || 'stream-one'} />
            <InsetMiniTile
              label={t('cores.xPaddingBytes')}
              value={coreSettings?.x_padding_bytes || '100-1000'}
            />
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {templates.map((tpl) => {
              const copy = templateCopy[tpl.id];
              return (
                <div
                  key={tpl.id}
                  data-testid={`core-template-card-${tpl.id}`}
                  className="flex flex-col gap-1.5 rounded-md border border-line-divider bg-input px-3.5 py-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="type-table font-medium text-fg">{copy.title}</span>
                    <StatusBadge
                      tone={tpl.custom ? 'violet' : 'ok'}
                      label={
                        tpl.custom && tpl.sizeLabel
                          ? t('cores.badgeCustomSize', { size: tpl.sizeLabel })
                          : t('cores.badgeDefault')
                      }
                      size="sm"
                    />
                  </div>
                  <span className="type-meta text-fg-muted">
                    {tpl.custom ? copy.customDesc : copy.defaultDesc}
                  </span>
                </div>
              );
            })}
          </div>
        </>
      )}
    </section>
  );
}
