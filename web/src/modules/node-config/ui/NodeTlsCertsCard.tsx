import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  ConfirmDialog,
  InlineAlertBanner,
  Pill,
  Refresh,
  Skeleton,
  StatusBadge,
  type StatusTone,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesKeys, nodesMutations, nodesQueries } from '@/modules/nodes';
import {
  formatTlsCertDate,
  formatTlsChallengeLabel,
  getTlsCertDaysRemaining,
  getTlsCertStatusTone,
  hasNodeManagedAcmeTls,
} from '../model/tlsCertsModel';
import { SpecCard } from './NodeCoreReadOnlyParts';

export interface NodeTlsCertsCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
  embedded?: boolean;
  canMutate?: boolean;
}

function mapBadgeTone(tone: ReturnType<typeof getTlsCertStatusTone>): StatusTone {
  if (tone === 'err') return 'crit';
  return tone;
}

export function NodeTlsCertsCard({
  node,
  coreConfig,
  embedded = false,
  canMutate = true,
}: NodeTlsCertsCardProps) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const [renewError, setRenewError] = useState<{ certId: number; message: string } | null>(null);
  const [renewingId, setRenewingId] = useState<number | null>(null);
  const [confirmTarget, setConfirmTarget] = useState<Schemas['NodeTLSCertDTO'] | null>(null);

  const acmeConfigured = hasNodeManagedAcmeTls(node, coreConfig);
  const certsQuery = useQuery({
    ...nodesQueries.tlsCerts(node.id),
    enabled: node.id > 0,
  });

  const renewMutation = useMutation({
    ...nodesMutations.renewTlsCert(),
    onMutate: ({ certId }) => {
      setRenewError(null);
      setRenewingId(certId);
    },
    onSuccess: (updated) => {
      setRenewError(null);
      setConfirmTarget(null);
      queryClient.setQueryData(
        nodesKeys.tlsCerts(node.id),
        (prev: { items: Schemas['NodeTLSCertDTO'][] } | undefined) => {
          if (!prev) return { items: [updated] };
          return {
            items: prev.items.map((item) => (item.id === updated.id ? updated : item)),
          };
        },
      );
      void queryClient.invalidateQueries({ queryKey: nodesKeys.tlsCerts(node.id) });
    },
    onError: (err, { certId }) => {
      setConfirmTarget(null);
      const msg = err instanceof Error && err.message ? err.message : t('nodes.coreTab.tlsCertsRenewFailed');
      setRenewError({ certId, message: msg });
    },
    onSettled: () => {
      setRenewingId(null);
    },
  });

  const certs = certsQuery.data?.items ?? [];
  if (!embedded && !acmeConfigured && certs.length === 0 && !certsQuery.isError) {
    return null;
  }

  const statusLabel = (status: Schemas['NodeTLSCertDTO']['status']) => {
    switch (status) {
      case 'valid':
        return t('nodes.coreTab.tlsCertStatusValid');
      case 'expiring':
        return t('nodes.coreTab.tlsCertStatusExpiring');
      case 'error':
        return t('nodes.coreTab.tlsCertStatusError');
      default:
        return t('nodes.coreTab.tlsCertStatusPending');
    }
  };

  const getActionMeta = (cert: Schemas['NodeTLSCertDTO']) => {
    if (cert.status === 'error' || cert.status === 'pending') {
      return {
        label: t('nodes.coreTab.tlsCertsRetryAction'),
        variant: 'secondary' as const,
        confirmTitle: t('nodes.coreTab.tlsCertsConfirmRetryTitle', { domain: cert.domain }),
        confirmDesc: t('nodes.coreTab.tlsCertsConfirmRetryDesc'),
        confirmLabel: t('nodes.coreTab.tlsCertsConfirmRetryAction'),
      };
    }
    if (cert.status === 'expiring') {
      return {
        label: t('nodes.coreTab.tlsCertsRenewNowAction'),
        variant: 'secondary' as const,
        confirmTitle: t('nodes.coreTab.tlsCertsConfirmRenewTitle', { domain: cert.domain }),
        confirmDesc: t('nodes.coreTab.tlsCertsConfirmRenewDesc'),
        confirmLabel: t('nodes.coreTab.tlsCertsConfirmRenewAction'),
      };
    }
    return {
      label: t('nodes.coreTab.tlsCertsForceReissueAction'),
      variant: 'ghost' as const,
      confirmTitle: t('nodes.coreTab.tlsCertsConfirmForceTitle', { domain: cert.domain }),
      confirmDesc: t('nodes.coreTab.tlsCertsConfirmForceDesc'),
      confirmLabel: t('nodes.coreTab.tlsCertsConfirmForceAction'),
    };
  };

  const confirmMeta = confirmTarget ? getActionMeta(confirmTarget) : null;

  const body = (
    <div className="flex flex-col gap-3">
      <p className="type-meta rounded-md border border-line-hairline bg-canvas/45 px-3 py-2 text-fg-secondary">
        {t('nodes.coreTab.tlsCertsAutoRenewNote')}
      </p>

      {certsQuery.isLoading ? (
        <Skeleton variant="row" className="h-14" />
      ) : certsQuery.isError ? (
        <InlineAlertBanner
          severity="error"
          message={
            certsQuery.error instanceof Error
              ? certsQuery.error.message
              : t('nodes.coreTab.tlsCertsLoadFailed')
          }
          action={{ label: t('nodes.detail.retry'), onClick: () => void certsQuery.refetch() }}
        />
      ) : certs.length === 0 ? (
        <InlineAlertBanner severity="info" message={t('nodes.coreTab.tlsCertsPendingSyncHint')} />
      ) : (
        <div className="flex flex-col divide-y divide-line-divider">
          {certs.map((cert) => {
            const isRenewing = renewingId === cert.id && renewMutation.isPending;
            const badgeTone = mapBadgeTone(getTlsCertStatusTone(cert.status));
            const actionMeta = getActionMeta(cert);
            const daysLeft = getTlsCertDaysRemaining(cert.not_after);

            return (
              <div
                key={cert.id}
                data-testid={`node-tls-cert-row-${cert.id}`}
                className="flex flex-col gap-2 py-3 first:pt-1 last:pb-0"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <span
                      translate="no"
                      className="type-mono-sm max-w-full truncate font-semibold text-fg"
                      title={cert.domain}
                    >
                      {cert.domain}
                    </span>
                    <StatusBadge size="sm" tone={badgeTone} label={statusLabel(cert.status)} />
                    <Pill size="xs" className="border-line-hairline bg-input text-fg-secondary">
                      {formatTlsChallengeLabel(cert.challenge_type)}
                    </Pill>
                  </div>

                  {canMutate ? (
                    <Button
                      variant={actionMeta.variant}
                      size="sm"
                      leftIcon={<Refresh size={13} />}
                      loading={isRenewing}
                      disabled={renewMutation.isPending}
                      data-testid={`node-tls-cert-renew-${cert.id}`}
                      onClick={() => setConfirmTarget(cert)}
                    >
                      {actionMeta.label}
                    </Button>
                  ) : null}
                </div>

                <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[0.75rem] text-fg-muted">
                  <span>
                    {t('nodes.coreTab.tlsCertsExpiresLabel')}:{' '}
                    <span translate="no" className="font-mono text-fg-secondary">
                      {formatTlsCertDate(cert.not_after)}
                    </span>
                    {daysLeft !== null ? (
                      <span className="ml-1 text-fg-muted">
                        ({t('nodes.coreTab.tlsCertsDaysShort', { days: daysLeft })})
                      </span>
                    ) : null}
                  </span>
                  {cert.issuer ? (
                    <span className="min-w-0 truncate" title={cert.issuer}>
                      {t('nodes.coreTab.tlsCertsIssuerLabel')}: {cert.issuer}
                    </span>
                  ) : null}
                </div>

                {cert.last_error ? (
                  <p
                    className={cn(
                      'rounded border border-crit/35 bg-crit-tint/40 px-2.5 py-1.5 text-[0.75rem] break-words text-crit',
                    )}
                    data-testid={`node-tls-cert-error-${cert.id}`}
                  >
                    {cert.last_error}
                  </p>
                ) : null}

                {renewError && renewError.certId === cert.id ? (
                  <InlineAlertBanner severity="error" message={renewError.message} />
                ) : null}
              </div>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={confirmTarget !== null}
        onOpenChange={(next) => {
          if (!next && !renewMutation.isPending) setConfirmTarget(null);
        }}
        variant="destructive"
        title={confirmMeta?.confirmTitle ?? ''}
        description={confirmMeta?.confirmDesc ?? ''}
        confirmLabel={confirmMeta?.confirmLabel ?? t('nodes.coreTab.tlsCertsRenewAction')}
        cancelLabel={t('nodes.dialogs.cancel')}
        loading={renewMutation.isPending}
        onConfirm={() => {
          if (confirmTarget) {
            renewMutation.mutate({ id: node.id, certId: confirmTarget.id });
          }
        }}
      />
    </div>
  );

  if (embedded) {
    return <div data-testid="node-tls-certs-card">{body}</div>;
  }

  return (
    <div data-testid="node-tls-certs-card">
      <SpecCard
        title={t('nodes.coreTab.tlsCertsTitle')}
        eyebrow={certs.length > 0 ? String(certs.length) : undefined}
      >
        {body}
      </SpecCard>
    </div>
  );
}
