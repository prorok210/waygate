import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { authApi, queryKeys } from '../../api/queries';
import type { SessionInfoDTO } from '../../api/types';
import { useAuth } from '../../app/AuthContext';
import { Button, ConfirmDialog, DataTable, EmptyState, StatusBadge, useToast } from '../../components/ui';
import type { DataTableColumn } from '../../components/ui';
import { NavAccount } from '../../components/icons';
import { formatDateTime } from './accountUtils';

export function SessionsTab() {
  const { clearSession } = useAuth();
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const [sessionToRevoke, setSessionToRevoke] = useState<SessionInfoDTO | null>(null);
  const [revokeOthersOpen, setRevokeOthersOpen] = useState(false);

  const sessionsQuery = useQuery({
    queryKey: queryKeys.auth.sessions(),
    queryFn: authApi.listSessions,
  });

  const sessions = useMemo(() => sessionsQuery.data?.items ?? [], [sessionsQuery.data]);
  const otherSessionsCount = useMemo(() => sessions.filter((session) => !session.current).length, [sessions]);

  const revokeSingleMutation = useMutation({
    mutationFn: (session: SessionInfoDTO) => authApi.revokeSession(String(session.id)),
    onSuccess: (_res, session) => {
      if (session.current) {
        clearSession();
        return;
      }
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.sessions() });
      toast({
        severity: 'success',
        title: 'Session revoked',
        description: `Session #${session.id} has been terminated.`,
      });
      setSessionToRevoke(null);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Unable to revoke session.';
      toast({
        severity: 'error',
        title: 'Failed to revoke session',
        description: msg,
      });
    },
  });

  const revokeOthersMutation = useMutation({
    mutationFn: () => authApi.revokeOtherSessions(),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.auth.sessions() });
      toast({
        severity: 'success',
        title: 'Other sessions revoked',
        description: `Revoked ${res.revoked} other session(s).`,
      });
      setRevokeOthersOpen(false);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.error : 'Unable to revoke other sessions.';
      toast({
        severity: 'error',
        title: 'Failed to revoke sessions',
        description: msg,
      });
    },
  });

  const columns: DataTableColumn<SessionInfoDTO>[] = [
    {
      key: 'client',
      header: 'Device / User-Agent',
      renderCell: (row) => (
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span
            className="type-table max-w-[320px] truncate text-[#F8FAFC]"
            title={row.user_agent || 'Unknown client'}
          >
            {row.user_agent || 'Unknown client'}
          </span>
          {row.current ? (
            <StatusBadge variant="active" size="sm" label="Current Session" />
          ) : (
            <StatusBadge variant="info" size="sm" label="Active" />
          )}
        </div>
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
      key: 'last_seen_at',
      header: 'Last Seen',
      renderCell: (row) => (
        <span translate="no" title={row.last_seen_at} className="type-mono-sm text-[#A0A4B8]">
          {formatDateTime(row.last_seen_at)}
        </span>
      ),
    },
    {
      key: 'expires_at',
      header: 'Expires',
      renderCell: (row) => (
        <span translate="no" title={row.expires_at} className="type-mono-sm text-[#A0A4B8]">
          {formatDateTime(row.expires_at)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      align: 'right',
      renderCell: (row) =>
        row.current ? (
          <Button
            variant="ghost"
            size="sm"
            disabled
            title="Current session cannot be revoked here"
            aria-label="Current session"
          >
            Current
          </Button>
        ) : (
          <Button
            variant="danger-outline"
            size="sm"
            aria-label={`Revoke session ${row.id}`}
            onClick={() => setSessionToRevoke(row)}
          >
            Revoke
          </Button>
        ),
    },
  ];

  const errorMessage = sessionsQuery.error
    ? sessionsQuery.error instanceof ApiError
      ? sessionsQuery.error.error
      : 'Failed to load active sessions.'
    : null;

  return (
    <div className="flex flex-col gap-4">
      <DataTable
        title="Active Sessions"
        variant="pill-list"
        columns={columns}
        rows={sessions}
        getRowKey={(row) => row.id}
        loading={sessionsQuery.isLoading}
        error={errorMessage}
        onRetry={() => void sessionsQuery.refetch()}
        toolbar={
          <Button
            variant="danger-outline"
            size="sm"
            disabled={otherSessionsCount === 0}
            onClick={() => setRevokeOthersOpen(true)}
          >
            Revoke All Other Sessions
          </Button>
        }
        emptyState={
          <EmptyState
            icon={<NavAccount size={20} />}
            title="No active sessions"
            description="Active administrator sessions appear here."
          />
        }
      />

      <ConfirmDialog
        open={Boolean(sessionToRevoke)}
        onOpenChange={(open) => {
          if (!open) setSessionToRevoke(null);
        }}
        variant="destructive"
        title="Revoke Session"
        description={
          sessionToRevoke
            ? `Revoke session #${sessionToRevoke.id} (${sessionToRevoke.user_agent || 'Unknown client'})? That browser will be signed out immediately.`
            : ''
        }
        confirmLabel="Revoke Session"
        loading={revokeSingleMutation.isPending}
        onConfirm={async () => {
          if (sessionToRevoke) {
            await revokeSingleMutation.mutateAsync(sessionToRevoke);
          }
        }}
      />

      <ConfirmDialog
        open={revokeOthersOpen}
        onOpenChange={setRevokeOthersOpen}
        variant="destructive"
        title="Revoke All Other Sessions"
        description={`Sign out ${otherSessionsCount} other active session(s)? Your current browser session will remain active.`}
        confirmLabel="Revoke Other Sessions"
        loading={revokeOthersMutation.isPending}
        onConfirm={async () => {
          await revokeOthersMutation.mutateAsync();
        }}
      />
    </div>
  );
}
