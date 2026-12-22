import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  InlineAlertBanner,
  Pill,
  Refresh,
  Skeleton,
  StatusBadge,
  type StatusTone,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesMutations } from '@/modules/nodes';
import { nodesKeys, nodesQueries } from '@/modules/nodes';
import {
  formatTlsCertDate,
  formatTlsChallengeLabel,
  getTlsCertStatusTone,
  hasNodeManagedAcmeTls,
} from '../model/tlsCertsModel';
import { SpecCard } from './NodeCoreReadOnlyParts';

export interface NodeTlsCertsCardProps {
  node: Schemas['NodeDTO'];
  coreConfig?: Record<string, unknown>;
}

function mapBadgeTone(tone: ReturnType<typeof getTlsCertStatusTone>): StatusTone {
  if (tone === 'err') return 'crit';
  return tone;
}

export function NodeTlsCertsCard({ node, coreConfig }: NodeTlsCertsCardProps) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const [renewError, setRenewError] = useState<{ certId: number; message: string } | null>(null);
  const [renewingId, setRenewingId] = useState<number | null>(null);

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
      const msg = err instanceof Error && err.message ? err.message : t('nodes.coreTab.tlsCertsRenewFailed');
      setRenewError({ certId, message: msg });
    },
    onSettled: () => {
      setRenewingId(null);
    },
  });

  const certs = certsQuery.data?.items ?? [];
  if (!acmeConfigured && certs.length === 0 && !certsQuery.isError) {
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

  return (
    <div data-testid="node-tls-certs-card">
      <SpecCard
        title={t('nodes.coreTab.tlsCertsTitle')}
        eyebrow={certs.length > 0 ? String(certs.length) : undefined}
      >
        <div className="flex flex-col gap-3">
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
                return (
                  <div
                    key={cert.id}
                    data-testid={`node-tls-cert-row-${cert.id}`}
                    className="flex flex-col gap-2 py-2.5 first:pt-0 last:pb-0"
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

                      <Button
                        variant="secondary"
                        size="sm"
                        leftIcon={<Refresh size={13} />}
                        loading={isRenewing}
                        disabled={renewMutation.isPending}
                        data-testid={`node-tls-cert-renew-${cert.id}`}
                        onClick={() => renewMutation.mutate({ id: node.id, certId: cert.id })}
                      >
                        {t('nodes.coreTab.tlsCertsRenewAction')}
                      </Button>
                    </div>

                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[0.75rem] text-fg-muted">
                      <span>
                        {t('nodes.coreTab.tlsCertsExpiresLabel')}:{' '}
                        <span translate="no" className="font-mono text-fg-secondary">
                          {formatTlsCertDate(cert.not_after)}
                        </span>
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
                          'rounded border border-crit-line bg-crit-tint/40 px-2.5 py-1.5 text-[0.75rem] break-words text-crit',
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
        </div>
      </SpecCard>
    </div>
  );
}
