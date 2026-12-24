import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import { Button, Mirror, PauseIcon, Pill, PlayIcon, Plus, Probe, StatusBadge, Trash } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type MirrorRecordDTO, mirrorsQueries } from '../api/mirrors.queries';
import { useMirrorActions } from '../hooks/useMirrorActions';
import { getMirrorCertExpiryStatus } from '../model/mirrorValidation';
import { MirrorDeleteDialog } from './MirrorDeleteDialog';
import { MirrorStatusBadge } from './MirrorStatusBadge';

export interface NodeMirrorsCardProps {
  node: Schemas['NodeDTO'];
  onAddMirror: () => void;
  onEditMirror: (mirror: MirrorRecordDTO) => void;
}

export function NodeMirrorsCard({ node, onAddMirror, onEditMirror }: NodeMirrorsCardProps) {
  const { t } = useI18n();
  const mirrorsQuery = useQuery(mirrorsQueries.list(node.id));
  const actions = useMirrorActions();
  const [deleteTarget, setDeleteTarget] = useState<MirrorRecordDTO | null>(null);

  const mirrors = mirrorsQuery.data?.items ?? [];

  return (
    <section
      data-testid="node-mirrors-card"
      className="waygate-card flex flex-col gap-4 rounded-xl border border-line-hairline bg-surface p-4 sm:p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <div className="flex items-center gap-2">
            <Mirror size={16} className="shrink-0 text-fg-secondary" />
            <h3 className="type-heading-display text-fg">{t('mirrors.nodeCard.heading')}</h3>
          </div>
          <p className="type-meta text-fg-secondary">{t('mirrors.nodeCard.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Link
            to="/subscriptions"
            search={{ tab: 'mirrors' }}
            className="type-meta text-accent-signal hover:underline"
          >
            {t('mirrors.nodeCard.manageAll')}
          </Link>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            onClick={onAddMirror}
          >
            {t('mirrors.addMirror')}
          </Button>
        </div>
      </div>

      {mirrorsQuery.isError ? (
        <span className="type-meta text-crit">
          {mirrorsQuery.error instanceof Error ? mirrorsQuery.error.message : t('mirrors.loadError')}
        </span>
      ) : mirrors.length === 0 ? (
        <span className="type-meta text-fg-secondary">{t('mirrors.nodeCard.empty')}</span>
      ) : (
        <div className="flex flex-col gap-2.5">
          {mirrors.map((mirror) => {
            const isBusy = actions.busyMirrorId === mirror.id;
            const expiry = getMirrorCertExpiryStatus(mirror.cert_not_after);
            return (
              <div
                key={mirror.id}
                data-testid={`node-mirror-row-${mirror.id}`}
                onClick={() => onEditMirror(mirror)}
                className="flex cursor-pointer flex-wrap items-center justify-between gap-3 rounded-lg border border-line-hairline bg-input px-3.5 py-2.5 transition-colors hover:border-line-control-hover"
              >
                <div className="flex min-w-0 flex-col gap-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span translate="no" className="type-mono-sm text-fg">
                      {mirror.url}
                    </span>
                    <MirrorStatusBadge status={mirror.status} />
                    <Pill size="sm" className="border-line-hairline bg-muted-tint text-fg-secondary">
                      {t(`mirrors.tlsModes.${mirror.tls_mode}`)}
                    </Pill>
                    {mirror.auto_dns ? (
                      <StatusBadge
                        tone={mirror.dns_proxied ? 'info' : 'ok'}
                        size="sm"
                        label={
                          mirror.dns_proxied
                            ? t('mirrors.cert.autoDnsProxied')
                            : t('mirrors.cert.autoDnsDirect')
                        }
                      />
                    ) : null}
                    {expiry.level === 'expired' ? (
                      <StatusBadge tone="crit" size="sm" label={t('mirrors.cert.expired')} />
                    ) : expiry.level === 'expiring' ? (
                      <StatusBadge
                        tone="warn"
                        size="sm"
                        label={t('mirrors.cert.expiringSoon', { days: expiry.daysLeft ?? 0 })}
                      />
                    ) : null}
                  </div>
                  <div className="flex flex-wrap items-center gap-3">
                    <span className="type-mono-sm text-fg-muted">
                      {mirror.cert_not_after
                        ? t('mirrors.cert.expiresAt', { date: formatUtcTimestamp(mirror.cert_not_after) })
                        : t('mirrors.cert.noCert')}
                    </span>
                    {mirror.acme_last_error ? (
                      <span translate="no" className="type-mono-sm text-crit">
                        {t('mirrors.cert.acmeErrorPrefix', { error: mirror.acme_last_error })}
                      </span>
                    ) : mirror.last_error ? (
                      <span translate="no" className="type-mono-sm text-crit">
                        {mirror.last_error}
                      </span>
                    ) : null}
                  </div>
                </div>

                <div className="flex flex-nowrap items-center gap-1" onClick={(e) => e.stopPropagation()}>
                  <Button
                    type="button"
                    variant="icon-only"
                    size="sm"
                    className="size-9 p-0 md:size-7"
                    loading={isBusy}
                    disabled={!mirror.enabled || isBusy}
                    aria-label={t('mirrors.actions.checkNow')}
                    title={t('mirrors.actions.checkNow')}
                    onClick={() => actions.checkMirror(mirror)}
                  >
                    {!isBusy ? <Probe size={14} /> : null}
                  </Button>
                  <Button
                    type="button"
                    variant="icon-only"
                    size="sm"
                    className="size-9 p-0 md:size-7"
                    disabled={isBusy}
                    aria-label={mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable')}
                    title={mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable')}
                    onClick={() => actions.toggleMirror(mirror, !mirror.enabled)}
                  >
                    {mirror.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                  </Button>
                  <Button
                    type="button"
                    variant="danger-ghost"
                    size="sm"
                    className="size-9 p-0 md:size-7"
                    disabled={isBusy}
                    aria-label={`${t('mirrors.actions.delete')} ${mirror.domain}`}
                    title={t('mirrors.actions.delete')}
                    onClick={() => setDeleteTarget(mirror)}
                  >
                    <Trash size={14} />
                  </Button>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <MirrorDeleteDialog
        mirror={deleteTarget}
        onOpenChange={(next) => {
          if (!next) setDeleteTarget(null);
        }}
        loading={actions.deletePending}
        onConfirm={async (mirror, cleanupDns) => {
          await actions.deleteMirror(mirror, cleanupDns);
          setDeleteTarget(null);
        }}
      />
    </section>
  );
}
