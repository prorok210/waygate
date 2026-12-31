import type { Schemas } from '@/api/types';
import { formatHostPort, formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DetailEntityLinkList,
  type DetailEntityLinkItem,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  DetailTimestampTile,
  EntityDetailDrawer,
  InlineAlertBanner,
  InsetMiniTile,
  NavChains,
  Probe,
  ProtocolBadge,
  SecurityBadge,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { IngressProtocolBadge } from './IngressProtocolBadge';

export interface GatewayDetailDrawerProps {
  gateway: Schemas['GatewayDTO'] | null;
  linkedChains: readonly Schemas['ChainDTO'][];
  isProbing?: boolean;
  probeError?: string;
  canMutate?: boolean;
  onClose: () => void;
  onProbe?: (gw: Schemas['GatewayDTO']) => void;
  onEdit?: (gw: Schemas['GatewayDTO']) => void;
}

export function GatewayDetailDrawer({
  gateway,
  linkedChains,
  isProbing = false,
  probeError,
  canMutate = true,
  onClose,
  onProbe,
  onEdit,
}: GatewayDetailDrawerProps) {
  const { t } = useI18n();
  const endpoint = gateway ? formatHostPort(gateway.summary?.host, gateway.summary?.port) : '';
  const host = (gateway?.summary?.host || '').trim();
  const egressIp = (gateway?.last_probe_egress_ip || '').trim();
  const showDistinctEgressIp = Boolean(egressIp && egressIp !== host);
  const transport = (gateway?.summary?.transport || '').trim();
  const security = (gateway?.summary?.security || 'none').trim();
  const sni = (gateway?.summary?.sni || '').trim();
  const effectiveError = gateway ? probeError || gateway.last_probe_error || '' : '';
  const probeOk = Boolean(
    gateway && !probeError && gateway.last_probe_at !== null && gateway.last_probe_ok === true,
  );
  const notProbed = Boolean(gateway && gateway.last_probe_at === null && !effectiveError);

  const chainItems: DetailEntityLinkItem[] = linkedChains.map((chain) => ({
    key: chain.id,
    title: chain.name,
    subtitle: chain.label || undefined,
    icon: <NavChains size={14} />,
    badge: (
      <StatusBadge
        variant={chain.enabled ? 'active' : 'disabled'}
        label={chain.enabled ? t('common.enabled') : t('common.disabled')}
        size="sm"
      />
    ),
    to: `/chains/${chain.id}`,
    ariaLabel: t('gateways.detail.inspectChainAria', { name: chain.name }),
  }));

  return (
    <EntityDetailDrawer
      open={Boolean(gateway)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={gateway?.name ?? ''}
      testId="gateway-detail-drawer"
      editTestId="gateway-detail-edit-button"
      onEdit={gateway && canMutate && onEdit ? () => onEdit(gateway) : undefined}
      editLabel={t('gateways.edit')}
      leadingActions={
        gateway && canMutate && onProbe ? (
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={<Probe size={14} />}
            loading={isProbing}
            onClick={() => onProbe(gateway)}
          >
            {isProbing ? t('gateways.probing') : t('gateways.probe')}
          </Button>
        ) : undefined
      }
      badges={
        gateway ? (
          <>
            <IngressProtocolBadge protocol={gateway.protocol} />
            {transport ? <ProtocolBadge protocol={transport} size="sm" /> : null}
            <SecurityBadge mode={security} label={security} size="sm" className="mono" />
            {isProbing ? (
              <StatusBadge variant="info" label={t('gateways.probing')} size="sm" />
            ) : notProbed ? (
              <StatusBadge variant="neutral" label={t('gateways.notProbed')} size="sm" />
            ) : (
              <StatusBadge
                variant={probeOk ? 'up' : 'failed'}
                label={probeOk ? t('gateways.healthy') : t('gateways.probeFailed')}
                size="sm"
              />
            )}
          </>
        ) : undefined
      }
      banner={
        gateway && !probeOk && effectiveError ? (
          <InlineAlertBanner severity="error" title={t('gateways.probeFailed')} message={effectiveError} />
        ) : undefined
      }
    >
      {gateway ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('gateways.detail.tileLatency')}
              value={
                gateway.last_probe_at !== null && gateway.last_probe_rtt_ms > 0
                  ? t('gateways.probeRttMs', { rtt: gateway.last_probe_rtt_ms })
                  : '—'
              }
              tone={probeOk ? 'ok' : !notProbed ? 'crit' : 'default'}
            />
            <DetailTimestampTile
              label={t('gateways.detail.tileLastProbe')}
              iso={gateway.last_probe_at}
              fallback={t('common.never')}
            />
          </DetailMetricGrid>

          <DetailSection title={t('gateways.detail.sectionConnection')}>
            <DetailList>
              <DetailRow label={t('gateways.colEndpoint')} value={endpoint} copyable />
              {showDistinctEgressIp ? (
                <DetailRow label={t('gateways.detail.tileEgressIp')} value={egressIp} copyable />
              ) : null}
              {sni ? <DetailRow label={t('gateways.fieldSni')} value={sni} copyable /> : null}
            </DetailList>
          </DetailSection>

          <DetailSection
            title={t('gateways.detail.sectionChains')}
            count={linkedChains.length}
            isEmpty={linkedChains.length === 0}
            emptyMessage={t('gateways.detail.noChains')}
          >
            <DetailEntityLinkList items={chainItems} onNavigate={onClose} />
          </DetailSection>

          <DetailSection title={t('gateways.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('gateways.detail.fieldCreated')}
                value={formatUtcTimestamp(gateway.created_at)}
                mono
              />
              <DetailRow
                label={t('gateways.detail.fieldUpdated')}
                value={formatUtcTimestamp(gateway.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
