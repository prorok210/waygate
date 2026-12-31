import { Link } from '@tanstack/react-router';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  Check,
  Chevron,
  Copy,
  DataTable,
  type DataTableColumn,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  EditIcon,
  EmptyState,
  HoverPopover,
  Mirror,
  MoreHorizontal,
  PauseIcon,
  PlayIcon,
  Probe,
  StatusBadge,
  TextInput,
  Trash,
} from '@/common/ui';
import { useDataTableLabels, useI18n } from '@/i18n';
import type { MirrorRecordDTO } from '../api/mirrors.queries';
import { getMirrorCertExpiryStatus } from '../model/mirrorValidation';
import { MirrorStatusBadge } from './MirrorStatusBadge';

export interface MirrorsTableProps {
  mirrors: readonly MirrorRecordDTO[];
  loading: boolean;
  error: string | null;
  onRetry: () => void;
  search: string;
  onSearchChange: (next: string) => void;
  busyMirrorId: number | null;
  copiedId: number | null;
  onCopyUrl: (mirror: MirrorRecordDTO) => void;
  onCheck: (mirror: MirrorRecordDTO) => void;
  onToggleEnabled: (mirror: MirrorRecordDTO, enabled: boolean) => void;
  onEdit: (mirror: MirrorRecordDTO) => void;
  onDelete: (mirror: MirrorRecordDTO) => void;
  onAddMirror?: () => void;
  canMutate?: boolean;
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
  onToggleEnabled,
  onEdit,
  onDelete,
  onAddMirror,
  canMutate = true,
}: MirrorsTableProps) {
  const { t } = useI18n();
  const tableLabels = useDataTableLabels();

  const columns: DataTableColumn<MirrorRecordDTO>[] = [
    {
      key: 'url',
      header: t('mirrors.columns.url'),
      stickyFirst: true,
      className: 'w-[28%]',
      renderCell: (mirror) => {
        const isCopied = copiedId === mirror.id;
        return (
          <button
            type="button"
            translate="no"
            title={`${isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}: ${mirror.url}`}
            aria-label={`${isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')} ${mirror.url}`}
            onClick={(e) => {
              e.stopPropagation();
              onCopyUrl(mirror);
            }}
            className="waygate-touch-target group/copy type-mono-sm -mx-1 inline-flex max-w-full min-w-0 cursor-pointer items-center gap-1 rounded-sm px-1 py-0.5 text-left text-fg transition-colors hover:bg-elevated/70 hover:text-accent-signal focus-visible:text-accent-signal"
          >
            <span className="truncate">{mirror.url}</span>
            {isCopied ? (
              <Check size={11} className="shrink-0 text-ok" aria-hidden="true" />
            ) : (
              <Copy
                size={11}
                className="shrink-0 text-fg-muted opacity-0 transition-opacity group-hover/copy:opacity-100 group-focus-visible/copy:opacity-100"
                aria-hidden="true"
              />
            )}
          </button>
        );
      },
    },
    {
      key: 'node',
      header: t('mirrors.columns.node'),
      className: 'w-[20%]',
      renderCell: (mirror) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Link
            to="/nodes/$id"
            params={{ id: String(mirror.node_id) }}
            translate="no"
            onClick={(e) => e.stopPropagation()}
            className="type-table truncate text-fg hover:text-accent-signal hover:underline"
          >
            {mirror.node_name || `#${mirror.node_id}`}
          </Link>
          <span className="type-mono-sm truncate text-fg-muted">
            {t(`mirrors.modes.${mirror.listen_mode}`)} · :{mirror.listen_port}
          </span>
        </div>
      ),
    },
    {
      key: 'tls',
      header: t('mirrors.columns.tls'),
      className: 'w-[24%]',
      renderCell: (mirror) => {
        const expiry = getMirrorCertExpiryStatus(mirror.cert_not_after);
        const fullExpiry = mirror.cert_not_after ? formatUtcTimestamp(mirror.cert_not_after) : '';
        const tooltip = fullExpiry
          ? t('mirrors.cert.expiresAt', { date: fullExpiry })
          : t('mirrors.cert.noCert');
        return (
          <div className="flex min-w-0 flex-col items-start gap-1" title={tooltip}>
            <span className="type-label max-w-full truncate text-fg">
              {t(`mirrors.tlsModes.${mirror.tls_mode}`)}
            </span>
            <div className="flex flex-wrap items-center gap-1.5">
              {mirror.auto_dns ? (
                <StatusBadge
                  tone={mirror.dns_proxied ? 'info' : 'ok'}
                  size="sm"
                  label={
                    mirror.dns_proxied ? t('mirrors.cert.autoDnsProxied') : t('mirrors.cert.autoDnsDirect')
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
              {mirror.acme_last_error ? (
                <span
                  translate="no"
                  title={mirror.acme_last_error}
                  className="type-mono-sm max-w-[165px] truncate text-crit"
                >
                  {t('mirrors.cert.acmeErrorPrefix', { error: mirror.acme_last_error })}
                </span>
              ) : null}
            </div>
          </div>
        );
      },
    },
    {
      key: 'status',
      header: t('mirrors.columns.status'),
      className: 'w-[20%]',
      renderCell: (mirror) => {
        const fullCheck = mirror.last_check_at ? formatUtcTimestamp(mirror.last_check_at) : '';
        const hasIssue = Boolean(mirror.last_error) || mirror.consecutive_failures > 0;
        const badgeNode = <MirrorStatusBadge status={mirror.status} />;
        return (
          <div className="flex items-center gap-2" title={!hasIssue && fullCheck ? fullCheck : undefined}>
            {hasIssue ? (
              <HoverPopover trigger={<span className="inline-flex cursor-help">{badgeNode}</span>}>
                <div className="flex max-w-[280px] flex-col gap-1">
                  {mirror.consecutive_failures > 0 ? (
                    <span className="type-mono-sm font-medium text-warn">
                      {t('mirrors.check.failuresCount', { count: mirror.consecutive_failures })}
                    </span>
                  ) : null}
                  {mirror.last_error ? (
                    <span translate="no" className="type-mono-sm break-words text-crit">
                      {mirror.last_error}
                    </span>
                  ) : null}
                  {fullCheck ? <span className="type-mono-sm text-fg-muted">{fullCheck}</span> : null}
                </div>
              </HoverPopover>
            ) : (
              badgeNode
            )}
            {mirror.last_latency_ms > 0 ? (
              <span className="type-mono-sm whitespace-nowrap text-fg-secondary tabular-nums">
                {t('mirrors.check.latencyMs', { ms: mirror.last_latency_ms })}
              </span>
            ) : null}
          </div>
        );
      },
    },
    ...(canMutate
      ? [
          {
            key: 'actions',
            header: t('mirrors.columns.actions'),
            align: 'right' as const,
            stickyLast: true,
            className: 'w-[76px] whitespace-nowrap pl-2 last:pr-3',
            renderCell: (mirror: MirrorRecordDTO) => {
              const isBusy = busyMirrorId === mirror.id;
              const toggleLabel = mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable');
              return (
                <div
                  data-testid={`mirror-actions-${mirror.id}`}
                  className="flex w-full flex-nowrap items-center justify-end gap-1"
                  onClick={(e) => e.stopPropagation()}
                >
                  <Button
                    type="button"
                    variant="icon-only"
                    size="sm"
                    className="size-9 p-0 md:size-7"
                    loading={isBusy}
                    disabled={!mirror.enabled || isBusy}
                    onClick={() => onCheck(mirror)}
                    aria-label={`${t('mirrors.actions.checkNow')} ${mirror.domain}`}
                    title={t('mirrors.actions.checkNow')}
                    data-testid={`mirror-check-${mirror.id}`}
                  >
                    {!isBusy ? <Probe size={14} /> : null}
                  </Button>
                  <DropdownMenu
                    align="end"
                    trigger={
                      <Button
                        type="button"
                        variant="icon-only"
                        size="sm"
                        className="size-9 p-0 md:size-7"
                        aria-label={t('mirrors.actions.moreActions', { domain: mirror.domain })}
                        title={t('common.moreActions')}
                        data-testid={`mirror-actions-menu-${mirror.id}`}
                      >
                        <MoreHorizontal size={14} />
                      </Button>
                    }
                  >
                    <DropdownMenuItem
                      value="edit"
                      icon={<EditIcon size={14} />}
                      data-testid={`mirror-edit-${mirror.id}`}
                      onSelect={() => onEdit(mirror)}
                    >
                      {t('mirrors.actions.edit')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      value="toggle"
                      icon={mirror.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
                      disabled={isBusy}
                      aria-label={`${toggleLabel} ${mirror.domain}`}
                      data-testid={`mirror-toggle-${mirror.id}`}
                      onSelect={() => onToggleEnabled(mirror, !mirror.enabled)}
                    >
                      {toggleLabel}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      value="delete"
                      tone="danger"
                      icon={<Trash size={14} />}
                      disabled={isBusy}
                      aria-label={`${t('mirrors.actions.delete')} ${mirror.domain}`}
                      data-testid={`mirror-delete-${mirror.id}`}
                      onSelect={() => onDelete(mirror)}
                    >
                      {t('mirrors.actions.delete')}
                    </DropdownMenuItem>
                  </DropdownMenu>
                </div>
              );
            },
          },
        ]
      : []),
  ];

  if (!loading && !error && mirrors.length === 0 && !search.trim()) {
    return (
      <EmptyState
        icon={<Mirror size={20} />}
        title={t('mirrors.emptyTitle')}
        description={t('mirrors.emptyDescription')}
        primaryAction={onAddMirror ? { label: t('mirrors.addMirror'), onClick: onAddMirror } : undefined}
      />
    );
  }

  return (
    <DataTable
      variant="dense"
      title={t('mirrors.heading')}
      columns={columns}
      rows={[...mirrors]}
      tableClassName="min-w-[780px] table-fixed"
      mobileSkeletonHeight={184}
      mobileSkeletonCount={3}
      getRowKey={(m) => m.id}
      onRowClick={canMutate ? (mirror) => onEdit(mirror) : undefined}
      labels={tableLabels}
      loading={loading}
      error={error}
      onRetry={onRetry}
      renderMobileCard={(mirror) => {
        const isBusy = busyMirrorId === mirror.id;
        const isCopied = copiedId === mirror.id;
        return (
          <div
            className="flex min-w-0 cursor-pointer flex-col gap-2.5"
            data-testid={`mobile-mirror-card-${mirror.id}`}
            onClick={canMutate ? () => onEdit(mirror) : undefined}
          >
            <div className="flex min-w-0 items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-1.5">
                <span translate="no" title={mirror.url} className="type-mono-sm min-w-0 truncate text-fg">
                  {mirror.url}
                </span>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="size-9 shrink-0 p-0"
                  aria-label={isCopied ? t('mirrors.actions.copied') : t('mirrors.actions.copyUrl')}
                  onClick={(e) => {
                    e.stopPropagation();
                    onCopyUrl(mirror);
                  }}
                >
                  {isCopied ? <Check size={13} /> : <Copy size={13} />}
                </Button>
              </div>
              <div className="flex shrink-0 items-center gap-1.5">
                <MirrorStatusBadge status={mirror.status} />
                <Chevron direction="right" size={16} aria-hidden="true" className="text-fg-muted" />
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-fg-secondary">
              <Link
                to="/nodes/$id"
                params={{ id: String(mirror.node_id) }}
                translate="no"
                onClick={(e) => e.stopPropagation()}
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
            {canMutate ? (
              <div className="flex flex-wrap items-center gap-2" onClick={(e) => e.stopPropagation()}>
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
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  leftIcon={mirror.enabled ? <PauseIcon size={12} /> : <PlayIcon size={12} />}
                  disabled={isBusy}
                  onClick={() => onToggleEnabled(mirror, !mirror.enabled)}
                >
                  {mirror.enabled ? t('mirrors.actions.disable') : t('mirrors.actions.enable')}
                </Button>
                <Button
                  type="button"
                  variant="danger-ghost"
                  size="sm"
                  disabled={isBusy}
                  onClick={() => onDelete(mirror)}
                >
                  {t('mirrors.actions.delete')}
                </Button>
              </div>
            ) : null}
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
