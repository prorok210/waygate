import { Link } from '@tanstack/react-router';
import type { MirrorDTO } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  Check,
  Copy,
  DataTable,
  type DataTableColumn,
  DropdownMenu,
  type DropdownMenuItemConfig,
  EmptyState,
  MoreVertical,
  NavSettings,
  PauseIcon,
  PlayIcon,
  Probe,
  Refresh,
  StatusBadge,
  TextInput,
} from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import { getMirrorCertExpiryStatus, isACMETLSMode } from '../model/mirrorValidation';
import { MirrorStatusBadge } from './MirrorStatusBadge';

export interface MirrorsTableProps {
  mirrors: readonly MirrorDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  search: string;
  onSearchChange: (next: string) => void;
  busyMirrorId: number | null;
  copiedId: number | null;
  onCopyUrl: (mirror: MirrorDTO) => void;
  onCheck: (mirror: MirrorDTO) => void;
  onRenew?: (mirror: MirrorDTO) => void;
  onToggleEnabled: (mirror: MirrorDTO, enabled: boolean) => void;
  onEdit: (mirror: MirrorDTO) => void;
  onDelete: (mirror: MirrorDTO) => void;
  onAddMirror?: () => void;
}

export function MirrorsTable({
  mirrors,
  loading,
  error,
  onRetry,
  search,
  onSearchChange,
  busyMirrorId,
  copiedId,
  onCopyUrl,
  onCheck,
  onRenew,
  onToggleEnabled,
  onEdit,
  onDelete,
  onAddMirror,
}: MirrorsTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const buildMenuItems = (mirror: MirrorDTO): DropdownMenuItemConfig[] => [
    ...(onRenew && isACMETLSMode(mirror.tls_mode)
      ? [
          {
            id: 'renew',
            label: t('mirrors.actions.renewTls'),
            icon: <Refresh size={13} />,
            onSelect: () => onRenew(mirror),
          },
        ]
      : []),
    {
      id: 'toggle',
      label: mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable'),
      icon: mirror.enabled ? <PauseIcon size={13} /> : <PlayIcon size={13} />,
      onSelect: () => onToggleEnabled(mirror, !mirror.enabled),
    },
    {
      id: 'edit',
      label: t('mirrors.actions.edit'),
      onSelect: () => onEdit(mirror),
    },
    {
      id: 'delete',
      label: t('mirrors.actions.delete'),
      tone: 'danger',
      separatorBefore: true,
      onSelect: () => onDelete(mirror),
    },
  ];

  const columns: DataTableColumn<MirrorDTO>[] = [
    {
      key: 'url',
      header: t('mirrors.columns.url'),
      stickyFirst: true,
      renderCell: (mirror) => {
        const isCopied = copiedId === mirror.id;
        return (
          <div className="flex min-w-0 items-center gap-2">
            <span translate="no" title={mirror.url} className="type-mono-sm max-w-[230px] truncate text-fg">
              {mirror.url}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="shrink-0"
              aria-label={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
              title={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
              onClick={() => onCopyUrl(mirror)}
            >
              {isCopied ? <Check size={13} /> : <Copy size={13} />}
            </Button>
          </div>
        );
      },
    },
    {
      key: 'node',
      header: t('mirrors.columns.node'),
      renderCell: (mirror) => (
        <Link
          to="/nodes/$id"
          params={{ id: String(mirror.node_id) }}
          translate="no"
          className="type-table text-fg hover:text-accent-signal hover:underline"
        >
          {mirror.node_name || `#${mirror.node_id}`}
        </Link>
      ),
    },
    {
      key: 'mode',
      header: t('mirrors.columns.modePort'),
      renderCell: (mirror) => (
        <div className="flex flex-col gap-0.5">
          <span className="type-label text-fg">{t(`mirrors.modes.${mirror.listen_mode}`)}</span>
          <span className="type-mono-sm text-fg-muted">:{mirror.listen_port}</span>
        </div>
      ),
    },
    {
      key: 'tls',
      header: t('mirrors.columns.tls'),
      renderCell: (mirror) => {
        const expiry = getMirrorCertExpiryStatus(mirror.cert_not_after);
        return (
          <div className="flex flex-col items-start gap-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="type-label text-fg">{t(`mirrors.tlsModes.${mirror.tls_mode}`)}</span>
              {mirror.auto_dns ? (
                <StatusBadge
                  tone={mirror.dns_proxied ? 'info' : 'muted'}
                  size="sm"
                  label={
                    mirror.dns_proxied ? t('mirrors.cert.autoDnsProxied') : t('mirrors.cert.autoDnsDirect')
                  }
                />
              ) : null}
            </div>
            <span className="type-mono-sm text-fg-muted">
              {mirror.cert_not_after
                ? t('mirrors.cert.expiresAt', { date: formatUtcTimestamp(mirror.cert_not_after) })
                : t('mirrors.cert.noCert')}
            </span>
            {expiry.level === 'expired' ? (
              <StatusBadge tone="crit" size="sm" label={t('mirrors.cert.expired')} />
            ) : expiry.level === 'expiring' ? (
              <StatusBadge
                tone="warn"
                size="sm"
                label={t('mirrors.cert.expiringSoon', { days: expiry.daysLeft ?? 0 })}
              />
            ) : null}
            {mirror.acme_last_error ? (
              <span
                translate="no"
                title={mirror.acme_last_error}
                className="type-mono-sm max-w-[200px] truncate text-crit"
              >
                {t('mirrors.cert.acmeErrorPrefix', { error: mirror.acme_last_error })}
              </span>
            ) : mirror.acme_last_renew_at ? (
              <span className="type-mono-sm text-fg-muted">
                {t('mirrors.cert.lastRenewedAt', {
                  date: formatUtcTimestamp(mirror.acme_last_renew_at),
                })}
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'status',
      header: t('mirrors.columns.status'),
      renderCell: (mirror) => (
        <div className="flex flex-col items-start gap-1">
          <MirrorStatusBadge status={mirror.status} />
          {mirror.last_error ? (
            <span
              translate="no"
              title={mirror.last_error}
              className="type-mono-sm max-w-[200px] truncate text-crit"
            >
              {mirror.last_error}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'latency',
      header: t('mirrors.columns.latency'),
      renderCell: (mirror) => (
        <div className="flex flex-col gap-0.5">
          <span className="type-mono-sm text-fg">
            {mirror.last_latency_ms > 0 ? t('mirrors.check.latencyMs', { ms: mirror.last_latency_ms }) : '—'}
          </span>
          <span className="type-mono-sm text-fg-muted">
            {mirror.last_check_at ? formatUtcTimestamp(mirror.last_check_at) : t('mirrors.check.never')}
          </span>
          {mirror.consecutive_failures > 0 ? (
            <span className="type-mono-sm text-warn">
              {t('mirrors.check.failuresCount', { count: mirror.consecutive_failures })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'actions',
      header: t('mirrors.columns.actions'),
      align: 'right',
      stickyLast: true,
      renderCell: (mirror) => {
        const isBusy = busyMirrorId === mirror.id;
        return (
          <div className="flex w-full items-center justify-end gap-1.5">
            {onRenew && isACMETLSMode(mirror.tls_mode) ? (
              <Button
                type="button"
                variant="secondary"
                size="sm"
                leftIcon={<Refresh size={12} />}
                disabled={!mirror.enabled || isBusy}
                onClick={() => onRenew(mirror)}
                data-testid={`mirror-renew-${mirror.id}`}
              >
                {t('mirrors.actions.renewTls')}
              </Button>
            ) : null}
            <Button
              type="button"
              variant="secondary"
              size="sm"
              leftIcon={<Probe size={12} />}
              disabled={!mirror.enabled || isBusy}
              onClick={() => onCheck(mirror)}
            >
              {t('mirrors.actions.checkNow')}
            </Button>
            <DropdownMenu
              trigger={
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  aria-label={t('mirrors.actions.moreActions', { domain: mirror.domain })}
                  disabled={isBusy}
                >
                  <MoreVertical size={14} />
                </Button>
              }
              items={buildMenuItems(mirror)}
            />
          </div>
        );
      },
    },
  ];

  if (!loading && !error && mirrors.length === 0 && !search.trim()) {
    return (
      <EmptyState
        icon={<NavSettings size={20} />}
        title={t('mirrors.emptyTitle')}
        description={t('mirrors.emptyDescription')}
        primaryAction={onAddMirror ? { label: t('mirrors.addMirror'), onClick: onAddMirror } : undefined}
      />
    );
  }

  return (
    <DataTable
      title={t('mirrors.heading')}
      columns={columns}
      rows={[...mirrors]}
      getRowKey={(m) => m.id}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      renderMobileCard={(mirror) => {
        const isBusy = busyMirrorId === mirror.id;
        const isCopied = copiedId === mirror.id;
        return (
          <div className="flex min-w-0 flex-col gap-2.5" data-testid={`mobile-mirror-card-${mirror.id}`}>
            <div className="flex min-w-0 items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-1.5">
                <span translate="no" className="type-mono-sm truncate text-fg">
                  {mirror.url}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="shrink-0"
                  aria-label={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
                  onClick={() => onCopyUrl(mirror)}
                >
                  {isCopied ? <Check size={13} /> : <Copy size={13} />}
                </Button>
              </div>
              <MirrorStatusBadge status={mirror.status} />
            </div>
            <div className="flex flex-wrap items-center gap-2 text-fg-secondary">
              <Link
                to="/nodes/$id"
                params={{ id: String(mirror.node_id) }}
                translate="no"
                className="type-label text-fg hover:text-accent-signal hover:underline"
              >
                {mirror.node_name || `#${mirror.node_id}`}
              </Link>
              <span className="type-mono-sm">:{mirror.listen_port}</span>
              <span className="type-mono-sm">
                {mirror.last_latency_ms > 0
                  ? t('mirrors.check.latencyMs', { ms: mirror.last_latency_ms })
                  : '—'}
              </span>
            </div>
            {mirror.last_error || mirror.acme_last_error ? (
              <span translate="no" className="type-mono-sm break-words text-crit">
                {mirror.last_error || mirror.acme_last_error}
              </span>
            ) : null}
            <div className="flex flex-wrap items-center gap-2">
              {onRenew && isACMETLSMode(mirror.tls_mode) ? (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  leftIcon={<Refresh size={12} />}
                  disabled={!mirror.enabled || isBusy}
                  onClick={() => onRenew(mirror)}
                >
                  {t('mirrors.actions.renewTls')}
                </Button>
              ) : null}
              <Button
                type="button"
                variant="secondary"
                size="sm"
                leftIcon={<Probe size={12} />}
                disabled={!mirror.enabled || isBusy}
                onClick={() => onCheck(mirror)}
              >
                {t('mirrors.actions.checkNow')}
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={() => onEdit(mirror)}>
                {t('mirrors.actions.edit')}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => onToggleEnabled(mirror, !mirror.enabled)}
              >
                {mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable')}
              </Button>
              <Button type="button" variant="ghost" size="sm" onClick={() => onDelete(mirror)}>
                {t('mirrors.actions.delete')}
              </Button>
            </div>
          </div>
        );
      }}
      toolbar={
        <TextInput
          aria-label={t('mirrors.searchPlaceholder')}
          placeholder={t('mirrors.searchPlaceholder')}
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          className="w-full sm:w-64"
        />
      }
    />
  );
}
