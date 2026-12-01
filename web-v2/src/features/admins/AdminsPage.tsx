import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { adminsApi, queryKeys } from '../../api/queries';
import type { AdminDTO } from '../../api/types';
import { useAuth } from '../../app/AuthContext';
import {
  Button,
  ConfirmDialog,
  DataTable,
  EmptyState,
  InlineAlertBanner,
  StatusBadge,
  SubHeaderStrip,
  useToast,
} from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { NavAdmins, Plus } from '../../components/icons';
import { CreateAdminModal } from './CreateAdminModal';
import { StepUpResetPasswordModal } from './StepUpResetPasswordModal';
import { formatDateTime } from './adminUtils';

export function AdminsPage() {
  const { admin: currentAdmin } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [resetTarget, setResetTarget] = useState<AdminDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<AdminDTO | null>(null);
  const [deleteError, setDeleteError] = useState<{ code?: string; message: string } | null>(null);

  const adminsQuery = useQuery({
    queryKey: queryKeys.admins(),
    queryFn: adminsApi.list,
  });

  const admins = adminsQuery.data?.items ?? [];
  const isLastAdmin = admins.length <= 1;

  const deleteMutation = useMutation({
    mutationFn: (target: AdminDTO) => adminsApi.remove(target.id),
    onSuccess: (_res, target) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.admins() });
      toast({
        severity: 'success',
        title: 'Administrator deleted',
        description: `Account "${target.username}" has been removed.`,
      });
      setDeleteError(null);
      setDeleteTarget(null);
    },
    onError: (err) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.admins() });
      if (err instanceof ApiError) {
        setDeleteError({ code: err.code, message: err.error });
        return;
      }
      setDeleteError({
        message: err instanceof Error ? err.message : 'Unable to delete administrator.',
      });
    },
  });

  const columns: DataTableColumn<AdminDTO>[] = [
    {
      key: 'id',
      header: 'ID',
      renderCell: (row) => (
        <span translate="no" className="type-mono-sm text-[#A0A4B8]">
          #{row.id}
        </span>
      ),
    },
    {
      key: 'username',
      header: 'Username',
      renderCell: (row) => {
        const isSelf = currentAdmin?.id === row.id;
        return (
          <div className="flex flex-wrap items-center gap-2">
            <span translate="no" className="type-table text-[#F8FAFC]">
              {row.username}
            </span>
            {isSelf ? (
              <span className="type-meta rounded-full border border-[#9D86FF]/40 bg-[#211C38] px-2 py-0.5 text-[#9D86FF]">
                (You)
              </span>
            ) : null}
          </div>
        );
      },
    },
    {
      key: 'totp_enabled',
      header: '2FA Status',
      renderCell: (row) => (
        <StatusBadge
          variant={row.totp_enabled ? 'active' : 'muted'}
          tone={row.totp_enabled ? 'ok' : 'muted'}
          size="sm"
          label={row.totp_enabled ? '2FA Enabled' : '2FA Disabled'}
        />
      ),
    },
    {
      key: 'created_at',
      header: 'Created',
      renderCell: (row) => (
        <span translate="no" title={row.created_at} className="type-mono-sm text-[#A0A4B8]">
          {formatDateTime(row.created_at)}
        </span>
      ),
    },
    {
      key: 'updated_at',
      header: 'Updated',
      renderCell: (row) => (
        <span translate="no" title={row.updated_at} className="type-mono-sm text-[#A0A4B8]">
          {formatDateTime(row.updated_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (row) => {
        const isSelf = currentAdmin?.id === row.id;
        const deleteDisabled = isSelf || isLastAdmin;
        const disabledReason = isSelf
          ? 'You cannot delete your own account'
          : isLastAdmin
            ? 'Cannot delete the last remaining administrator'
            : undefined;

        return (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="secondary"
              size="sm"
              aria-label={`Reset password for ${row.username}`}
              onClick={() => setResetTarget(row)}
            >
              Reset Password
            </Button>
            <Button
              variant="danger-outline"
              size="sm"
              disabled={deleteDisabled}
              title={disabledReason}
              aria-label={`Delete admin ${row.username}`}
              onClick={() => {
                setDeleteError(null);
                setDeleteTarget(row);
              }}
            >
              Delete
            </Button>
          </div>
        );
      },
    },
  ];

  const errorMessage = adminsQuery.error
    ? adminsQuery.error instanceof ApiError
      ? adminsQuery.error.error
      : 'Failed to load administrators.'
    : null;

  return (
    <div className="flex flex-col gap-5 pb-8">
      <SubHeaderStrip
        breadcrumbs={[{ label: 'System' }, { label: 'Admin Accounts' }]}
        title="Admin Accounts"
        freshness="Flat administrator model — all accounts share full cluster access; password resets require acting-admin step-up verification."
        actions={
          <Button
            variant="primary"
            size="md"
            leftIcon={<Plus size={16} />}
            onClick={() => setCreateOpen(true)}
          >
            Add Admin
          </Button>
        }
      />

      <DataTable
        title="Administrators"
        variant="pill-list"
        columns={columns}
        rows={admins}
        getRowKey={(row) => row.id}
        loading={adminsQuery.isLoading}
        error={errorMessage}
        onRetry={() => void adminsQuery.refetch()}
        emptyState={
          <EmptyState
            icon={<NavAdmins size={20} />}
            title="No administrator accounts"
            description="Add an administrator account to grant control-plane access."
            primaryAction={{
              label: 'Add Admin',
              leftIcon: <Plus size={16} />,
              onClick: () => setCreateOpen(true),
            }}
          />
        }
      />

      <CreateAdminModal open={createOpen} onOpenChange={setCreateOpen} />

      <StepUpResetPasswordModal
        target={resetTarget}
        onOpenChange={(open) => {
          if (!open) setResetTarget(null);
        }}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) {
            setDeleteTarget(null);
            setDeleteError(null);
          }
        }}
        variant={deleteError?.code === 'conflict' ? 'conflict-409' : 'destructive'}
        title={deleteError?.code === 'conflict' ? 'Administrator Cannot Be Deleted' : 'Delete Administrator'}
        description={
          deleteTarget
            ? `Permanently delete administrator "${deleteTarget.username}" (#${deleteTarget.id})? All of their sessions will be revoked immediately.`
            : ''
        }
        confirmLabel={deleteError?.code === 'conflict' ? 'Close' : 'Delete Admin'}
        loading={deleteMutation.isPending}
        onConfirm={async () => {
          if (!deleteTarget) return;
          try {
            await deleteMutation.mutateAsync(deleteTarget);
          } catch {
            // Handled via onError so 409 conflict stays visible inside the dialog
          }
        }}
      >
        {deleteError ? (
          <InlineAlertBanner
            severity={deleteError.code === 'conflict' ? 'warning' : 'error'}
            code={deleteError.code}
            message={deleteError.message}
          />
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
