import { useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { authApi, queryKeys, systemApi } from '../../api/queries';
import { useAuth } from '../../app/AuthContext';
import {
  Button,
  InlineAlertBanner,
  InsetMiniTile,
  Skeleton,
  StatusBadge,
  useToast,
} from '../../components/ui';
import { formatBackupSize } from './settingsUtils';

export function SystemBackupTab() {
  const { health: authHealth } = useAuth();
  const { toast } = useToast();

  const [backupError, setBackupError] = useState<{
    code?: string;
    message: string;
    retryAfterSec?: number | null;
  } | null>(null);
  const [lastBackupInfo, setLastBackupInfo] = useState<{ filename: string; bytes: number } | null>(null);

  const healthQuery = useQuery({
    queryKey: queryKeys.health(),
    queryFn: authApi.health,
    initialData: authHealth ?? undefined,
  });

  const backupMutation = useMutation({
    mutationFn: systemApi.backup,
    onSuccess: (result) => {
      setBackupError(null);
      const filename = result.filename || 'waygate-backup.db';
      const objectUrl = URL.createObjectURL(result.blob);
      try {
        const anchor = document.createElement('a');
        anchor.href = objectUrl;
        anchor.download = filename;
        anchor.style.display = 'none';
        document.body.appendChild(anchor);
        anchor.click();
        anchor.remove();
      } finally {
        URL.revokeObjectURL(objectUrl);
      }

      const byteSize = result.blob.size || result.contentLength || 0;
      setLastBackupInfo({ filename, bytes: byteSize });
      toast({
        severity: 'success',
        title: 'Database snapshot downloaded',
        description: `${filename} (${formatBackupSize(byteSize)})`,
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setBackupError({
          code: err.code,
          message: err.error,
          retryAfterSec: err.retryAfterSec,
        });
        return;
      }
      setBackupError({
        message: err instanceof Error ? err.message : 'Unable to download SQLite backup.',
      });
    },
  });

  const health = healthQuery.data;
  const isHealthy = health?.status === 'ok';

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <section
        aria-labelledby="system-runtime-heading"
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5 lg:col-span-6"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-col gap-1">
            <h2 id="system-runtime-heading" className="type-heading-display text-[#F8FAFC]">
              Control Plane Runtime &amp; Build Info
            </h2>
            <p className="type-body text-[#A0A4B8]">
              Live control-plane health and compiled binary metadata.
            </p>
          </div>
          {health ? (
            <StatusBadge
              variant={isHealthy ? 'up' : 'degraded'}
              label={isHealthy ? 'Healthy' : health.status}
            />
          ) : null}
        </div>

        {healthQuery.isLoading && !health ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
            <Skeleton variant="row" />
          </div>
        ) : healthQuery.error && !health ? (
          <InlineAlertBanner
            severity="error"
            code={healthQuery.error instanceof ApiError ? healthQuery.error.code : undefined}
            message={
              healthQuery.error instanceof ApiError
                ? healthQuery.error.error
                : 'Unable to load control-plane health metadata.'
            }
            action={{ label: 'Retry', onClick: () => void healthQuery.refetch() }}
          />
        ) : health ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <InsetMiniTile
              label="Control Plane Status"
              value={isHealthy ? 'Healthy' : health.status}
              tone={isHealthy ? 'ok' : 'warn'}
            />
            <InsetMiniTile label="Version" value={health.version || 'dev'} />
            <InsetMiniTile label="Build Commit" value={health.commit || 'unknown'} />
            <InsetMiniTile
              label="Embedded Web UI"
              value={health.web_embedded ? 'Embedded (go:embed)' : 'External'}
            />
          </div>
        ) : null}
      </section>

      <section
        aria-labelledby="system-backup-heading"
        className="waygate-card flex flex-col gap-4 rounded-[16px] border border-white/8 bg-[#111118] p-5 lg:col-span-6"
      >
        <div className="flex flex-col gap-1">
          <h2 id="system-backup-heading" className="type-heading-display text-[#F8FAFC]">
            Database Snapshot Backup
          </h2>
          <p className="type-body text-[#A0A4B8]">
            Creates an atomic SQLite snapshot using <code className="type-mono-sm">VACUUM INTO</code> and
            streams it directly to your browser.
          </p>
        </div>

        <InlineAlertBanner
          severity="info"
          message="Backup files contain unencrypted node, provider, and session state — store securely."
        />

        {backupError ? (
          <InlineAlertBanner
            severity="error"
            code={backupError.code}
            message={backupError.message}
            retryAfterSec={backupError.retryAfterSec}
          />
        ) : null}

        {lastBackupInfo ? (
          <div className="flex items-center justify-between gap-3 rounded-[12px] border border-white/8 bg-[#0D0D14] px-3.5 py-2.5">
            <span className="type-meta text-[#A0A4B8]">Last downloaded snapshot</span>
            <span translate="no" className="type-mono-sm text-[#34D399]">
              {lastBackupInfo.filename} ({formatBackupSize(lastBackupInfo.bytes)})
            </span>
          </div>
        ) : null}

        <div className="mt-auto flex items-center justify-end pt-2">
          <Button
            variant="primary"
            size="md"
            loading={backupMutation.isPending}
            onClick={() => backupMutation.mutate()}
          >
            {backupMutation.isPending ? 'Creating VACUUM INTO snapshot…' : 'Download Database Snapshot'}
          </Button>
        </div>
      </section>
    </div>
  );
}
