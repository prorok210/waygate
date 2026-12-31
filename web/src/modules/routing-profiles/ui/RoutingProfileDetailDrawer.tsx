import { Link } from '@tanstack/react-router';
import type { Schemas } from '@/api/types';
import {
  CoreBadge,
  DetailList,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  Pill,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { type RoutingProfileDTO, isL7RoutingCoreType } from '../model/routingProfileModel';

export interface RoutingProfileDetailDrawerProps {
  profile: RoutingProfileDTO | null;
  gateways?: readonly Schemas['GatewayDTO'][];
  nodes?: readonly Schemas['NodeDTO'][];
  canMutate?: boolean;
  onClose: () => void;
  onEdit?: (profile: RoutingProfileDTO) => void;
}

function actionBadgeTone(action: string): 'ok' | 'warn' | 'crit' | 'info' | 'muted' {
  switch (action) {
    case 'block':
    case 'reject':
      return 'crit';
    case 'rate_limit':
      return 'warn';
    case 'gateway':
    case 'backend':
      return 'info';
    case 'direct':
      return 'ok';
    default:
      return 'muted';
  }
}

export function RoutingProfileDetailDrawer({
  profile,
  gateways = [],
  nodes = [],
  canMutate = true,
  onClose,
  onEdit,
}: RoutingProfileDetailDrawerProps) {
  const { t } = useI18n();
  const gatewayById = new Map(gateways.map((g) => [g.id, g]));
  const nodeById = new Map(nodes.map((n) => [n.id, n]));
  const isL7 = profile ? isL7RoutingCoreType(profile.core_type) : true;

  const coreLabel = !profile
    ? ''
    : profile.core_type === 'xray'
      ? t('routingProfiles.coreXray')
      : profile.core_type === 'singbox'
        ? t('routingProfiles.coreSingbox')
        : t('routingProfiles.coreHaproxy');

  return (
    <EntityDetailDrawer
      open={Boolean(profile)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={profile?.name ?? ''}
      subtitle={profile?.description || undefined}
      testId="routing-profile-detail-drawer"
      editTestId="routing-profile-detail-edit-button"
      onEdit={profile && canMutate && onEdit ? () => onEdit(profile) : undefined}
      editLabel={t('common.edit')}
      badges={
        profile ? (
          <>
            <CoreBadge coreType={profile.core_type} label={coreLabel} size="sm" />
            <StatusBadge
              variant={profile.enabled ? 'active' : 'disabled'}
              label={
                profile.enabled ? t('routingProfiles.statusEnabled') : t('routingProfiles.statusDisabled')
              }
              size="sm"
            />
            <Pill size="sm" className="bg-capsule text-fg-secondary tabular-nums">
              {t('routingProfiles.boundNodesLabel')}: {profile.bound_nodes}
            </Pill>
          </>
        ) : undefined
      }
    >
      {profile ? (
        <DetailSection
          title={t('routingProfiles.detail.sectionRules')}
          count={profile.rules.length}
          isEmpty={profile.rules.length === 0}
          emptyMessage={t('routingProfiles.detail.noRules')}
          bodyClassName="gap-2.5"
        >
          {profile.rules.map((rule, idx) => {
            const gw = rule.gateway_id ? gatewayById.get(rule.gateway_id) : undefined;
            const backendNode = rule.backend_node_id ? nodeById.get(rule.backend_node_id) : undefined;
            return (
              <div
                key={`${idx}-${rule.name ?? rule.action}`}
                className="flex flex-col gap-2 rounded-md border border-line-divider bg-input p-3"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="type-mono-sm text-fg-muted tabular-nums">#{idx + 1}</span>
                    <span className="type-table truncate font-medium text-fg">
                      {rule.name || t('routingProfiles.detail.ruleFallbackName', { index: idx + 1 })}
                    </span>
                  </div>
                  <StatusBadge
                    tone={actionBadgeTone(rule.action)}
                    size="sm"
                    label={t(`routingProfiles.actions.${rule.action}`)}
                  />
                </div>

                <DetailList>
                  {isL7 ? (
                    <>
                      {rule.domains && rule.domains.length > 0 ? (
                        <DetailRow label={t('routingProfiles.detail.fieldDomains')}>
                          <div className="flex flex-wrap justify-end gap-1">
                            {rule.domains.map((d) => (
                              <Pill key={d} size="xs" translate="no" className="mono bg-capsule text-fg">
                                {d}
                              </Pill>
                            ))}
                          </div>
                        </DetailRow>
                      ) : null}
                      {rule.ips && rule.ips.length > 0 ? (
                        <DetailRow label={t('routingProfiles.detail.fieldIps')}>
                          <div className="flex flex-wrap justify-end gap-1">
                            {rule.ips.map((ip) => (
                              <Pill key={ip} size="xs" translate="no" className="mono bg-capsule text-fg">
                                {ip}
                              </Pill>
                            ))}
                          </div>
                        </DetailRow>
                      ) : null}
                      {rule.rule_sets && rule.rule_sets.length > 0 ? (
                        <DetailRow label={t('routingProfiles.detail.fieldRuleSets')}>
                          <div className="flex flex-wrap justify-end gap-1">
                            {rule.rule_sets.map((rs) => (
                              <Pill key={rs} size="xs" translate="no" className="mono bg-capsule text-fg">
                                {rs}
                              </Pill>
                            ))}
                          </div>
                        </DetailRow>
                      ) : null}
                      {rule.ports ? (
                        <DetailRow label={t('routingProfiles.detail.fieldPorts')} value={rule.ports} mono />
                      ) : null}
                      {rule.protocols && rule.protocols.length > 0 ? (
                        <DetailRow
                          label={t('routingProfiles.detail.fieldProtocols')}
                          value={rule.protocols.join(', ')}
                          mono
                        />
                      ) : null}
                      {rule.network ? (
                        <DetailRow
                          label={t('routingProfiles.detail.fieldNetwork')}
                          value={rule.network}
                          mono
                        />
                      ) : null}
                      {rule.gateway_id ? (
                        <DetailRow label={t('routingProfiles.detail.fieldGateway')}>
                          <Link
                            to="/gateways"
                            search={{ gateway: String(rule.gateway_id) }}
                            onClick={onClose}
                            className="text-[0.8125rem] font-medium text-accent-signal hover:underline"
                          >
                            <span translate="no">{gw ? gw.name : `#${rule.gateway_id}`}</span>
                          </Link>
                        </DetailRow>
                      ) : null}
                    </>
                  ) : (
                    <>
                      {rule.sni && rule.sni.length > 0 ? (
                        <DetailRow label={t('routingProfiles.detail.fieldSni')}>
                          <div className="flex flex-wrap justify-end gap-1">
                            {rule.sni.map((s) => (
                              <Pill key={s} size="xs" translate="no" className="mono bg-capsule text-fg">
                                {s}
                              </Pill>
                            ))}
                          </div>
                        </DetailRow>
                      ) : null}
                      {rule.source_cidrs && rule.source_cidrs.length > 0 ? (
                        <DetailRow
                          label={t('routingProfiles.detail.fieldSourceCidrs')}
                          value={rule.source_cidrs.join(', ')}
                          mono
                        />
                      ) : null}
                      {rule.rate_limit_per_sec ? (
                        <DetailRow
                          label={t('routingProfiles.detail.fieldRateLimit')}
                          value={t('routingProfiles.detail.rateLimitValue', {
                            limit: rule.rate_limit_per_sec,
                            window: rule.rate_limit_window_sec ?? 10,
                          })}
                          mono
                        />
                      ) : null}
                      {rule.max_conn ? (
                        <DetailRow
                          label={t('routingProfiles.detail.fieldMaxConn')}
                          value={String(rule.max_conn)}
                          mono
                        />
                      ) : null}
                      {rule.backend_node_id ? (
                        <DetailRow label={t('routingProfiles.detail.fieldBackendNode')}>
                          <Link
                            to="/nodes/$id"
                            params={{ id: String(rule.backend_node_id) }}
                            onClick={onClose}
                            className="text-[0.8125rem] font-medium text-accent-signal hover:underline"
                          >
                            <span translate="no">
                              {backendNode ? backendNode.name : `#${rule.backend_node_id}`}
                            </span>
                          </Link>
                        </DetailRow>
                      ) : null}
                    </>
                  )}
                </DetailList>
              </div>
            );
          })}
        </DetailSection>
      ) : null}
    </EntityDetailDrawer>
  );
}
