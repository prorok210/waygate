import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  DetailList,
  DetailMetricGrid,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  InlineAlertBanner,
  InsetMiniTile,
  Lock,
  PauseIcon,
  Pill,
  PlayIcon,
  StatusBadge,
} from '@/common/ui';
import { useI18n, useStatusLabel } from '@/i18n';

const METRIC_UNIT_KEY_BY_METRIC: Record<
  Schemas['AlertMetric'],
  'percent' | 'bps' | 'load' | 'flag' | 'days'
> = {
  cpu_pct: 'percent',
  mem_used_pct: 'percent',
  net_rx_bps: 'bps',
  net_tx_bps: 'bps',
  disk_used_pct: 'percent',
  load1: 'load',
  node_down: 'flag',
  xray_down: 'flag',
  transit_down: 'flag',
  transit_degraded: 'flag',
  ip_unhealthy: 'flag',
  cert_expiry_days: 'days',
  mirror_down: 'flag',
  mirror_cert_expiry_days: 'days',
};

export interface AlertRuleDetailDrawerProps {
  rule: Schemas['AlertRuleDTO'] | null;
  toggling?: boolean;
  clearingMute?: boolean;
  canMutate?: boolean;
  onClose: () => void;
  onToggle?: (rule: Schemas['AlertRuleDTO']) => void;
  onClearMute?: (rule: Schemas['AlertRuleDTO']) => void;
  onEdit?: (rule: Schemas['AlertRuleDTO']) => void;
}

export function AlertRuleDetailDrawer({
  rule,
  toggling = false,
  clearingMute = false,
  canMutate = true,
  onClose,
  onToggle,
  onClearMute,
  onEdit,
}: AlertRuleDetailDrawerProps) {
  const { t } = useI18n();
  const statusLabel = useStatusLabel();
  const unitKey = rule ? METRIC_UNIT_KEY_BY_METRIC[rule.metric] : undefined;
  const localizedUnit = unitKey ? t(`alerts.ruleDetail.units.${unitKey}`) : '';
  const localizedHelper = rule ? t(`alerts.ruleDetail.metricHelpers.${rule.metric}`) : '';

  return (
    <EntityDetailDrawer
      open={Boolean(rule)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={rule?.name ?? ''}
      testId="alert-rule-detail-drawer"
      editTestId="alert-rule-detail-edit-button"
      onEdit={rule && canMutate && onEdit ? () => onEdit(rule) : undefined}
      editLabel={t('alerts.rules.actionEdit')}
      leadingActions={
        rule && canMutate && onToggle ? (
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={rule.enabled ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
            loading={toggling}
            onClick={() => onToggle(rule)}
          >
            {rule.enabled ? t('alerts.rules.actionDisable') : t('alerts.rules.actionEnable')}
          </Button>
        ) : undefined
      }
      badges={
        rule ? (
          <>
            <StatusBadge variant={rule.severity} label={statusLabel(rule.severity)} size="sm" />
            <StatusBadge
              variant={rule.enabled ? 'active' : 'disabled'}
              label={rule.enabled ? t('alerts.rules.statusEnabled') : t('alerts.rules.statusDisabled')}
              size="sm"
            />
            {rule.is_builtin ? (
              <Pill size="sm" icon={<Lock size={11} />} className="bg-accent-tint text-accent-signal">
                {t('alerts.rules.builtinBadge')}
              </Pill>
            ) : (
              <Pill size="sm" className="bg-capsule text-fg-secondary">
                {t('alerts.ruleDetail.originCustom')}
              </Pill>
            )}
          </>
        ) : undefined
      }
      banner={
        rule?.muted_until ? (
          <InlineAlertBanner
            severity="warning"
            title={t('alerts.ruleDetail.mutedTitle')}
            message={t('alerts.ruleDetail.mutedUntilDesc', { time: formatUtcTimestamp(rule.muted_until) })}
            action={
              canMutate && onClearMute
                ? {
                    label: clearingMute ? t('common.loading') : t('alerts.rules.actionClearMute'),
                    onClick: () => onClearMute(rule),
                  }
                : undefined
            }
          />
        ) : undefined
      }
    >
      {rule ? (
        <>
          <DetailMetricGrid>
            <InsetMiniTile
              label={t('alerts.ruleDetail.tileThreshold')}
              value={`${rule.operator} ${rule.threshold}${localizedUnit ? ` ${localizedUnit}` : ''}`}
            />
            <InsetMiniTile
              label={t('alerts.ruleDetail.tileDuration')}
              value={`${rule.duration_sec} ${t('common.unitSec')}`}
            />
          </DetailMetricGrid>

          <DetailSection title={t('alerts.ruleDetail.sectionCondition')}>
            <DetailList>
              <DetailRow label={t('alerts.ruleDrawer.metricLabel')} value={rule.metric} copyable />
              {localizedHelper ? (
                <DetailRow label={t('alerts.ruleDetail.fieldDescription')} value={localizedHelper} />
              ) : null}
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
