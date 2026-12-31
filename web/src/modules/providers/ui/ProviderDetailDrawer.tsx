import type { Schemas } from '@/api/types';
import { formatUtcTimestamp } from '@/common/format';
import {
  Button,
  CoreBadge,
  DetailEntityLinkList,
  type DetailEntityLinkItem,
  DetailList,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  InlineAlertBanner,
  NavNodes,
  Probe,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { type ProviderConnectionTestState, resolveProviderConnectionState } from '../model/providerHelpers';
import { ProviderCapabilityBadges } from './ProviderCapabilityBadges';
import { ProviderLogo } from './ProviderLogo';

export interface ProviderDetailDrawerProps {
  provider: Schemas['ProviderDTO'] | null;
  descriptor?: Schemas['ProviderDescriptorDTO'];
  boundNodes: readonly Schemas['NodeDTO'][];
  liveTestState?: ProviderConnectionTestState;
  testing?: boolean;
  testSupported?: boolean;
  canMutate?: boolean;
  onClose: () => void;
  onTestConnection?: (provider: Schemas['ProviderDTO']) => void;
  onEdit?: (provider: Schemas['ProviderDTO']) => void;
}

export function ProviderDetailDrawer({
  provider,
  descriptor,
  boundNodes,
  liveTestState,
  testing = false,
  testSupported = true,
  canMutate = true,
  onClose,
  onTestConnection,
  onEdit,
}: ProviderDetailDrawerProps) {
  const { t } = useI18n();
  const connState = provider ? resolveProviderConnectionState(provider, liveTestState) : undefined;
  const fieldLabelByKey = new Map((descriptor?.fields ?? []).map((f) => [f.key, f.label]));

  const publicEntries = Object.entries(provider?.public_config ?? {}).filter(
    ([, val]) => val !== undefined && val !== null && String(val).trim().length > 0,
  );
  const publicKeySet = new Set(publicEntries.map(([k]) => k));
  const secretKeys = (provider?.configured_keys ?? []).filter((k) => !publicKeySet.has(k));

  const nodeItems: DetailEntityLinkItem[] = boundNodes.map((node) => ({
    key: node.id,
    title: node.name,
    subtitle: node.public_domain || node.public_ipv4 || undefined,
    icon: <NavNodes size={14} />,
    badge: <CoreBadge coreType={node.core_type || 'none'} size="xs" />,
    to: `/nodes/${node.id}`,
    ariaLabel: t('providers.detail.inspectNodeAria', { name: node.name }),
  }));

  const connLabel = !connState
    ? t('providers.connectionNotTested')
    : connState.ok
      ? t('providers.connectionConnected')
      : t('providers.connectionFailed');

  return (
    <EntityDetailDrawer
      open={Boolean(provider)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={provider?.name ?? ''}
      testId="provider-detail-drawer"
      editTestId="provider-detail-edit-button"
      onEdit={provider && canMutate && onEdit ? () => onEdit(provider) : undefined}
      editLabel={t('providers.edit')}
      leadingActions={
        provider && canMutate && onTestConnection ? (
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={<Probe size={14} />}
            loading={testing}
            disabled={!testSupported}
            title={!testSupported ? t('providers.testUnsupportedTooltip') : undefined}
            onClick={() => onTestConnection(provider)}
          >
            {testing ? t('providers.testingConnection') : t('providers.testConnection')}
          </Button>
        ) : undefined
      }
      badges={
        provider ? (
          <>
            <span className="inline-flex h-6 items-center gap-1.5 rounded-full border border-line-hairline bg-surface px-2.5">
              <ProviderLogo
                kind={provider.kind}
                category={provider.category}
                source={descriptor?.source}
                size="sm"
                className="size-4"
              />
              <span translate="no" className="text-[0.75rem] leading-none font-medium text-fg">
                {descriptor?.display_name ?? provider.kind}
              </span>
            </span>
            <StatusBadge
              variant={!connState ? 'neutral' : connState.ok ? 'up' : 'failed'}
              label={connLabel}
              size="sm"
            />
            {descriptor ? <ProviderCapabilityBadges capabilities={descriptor.capabilities} /> : null}
          </>
        ) : undefined
      }
      banner={
        connState && !connState.ok && connState.detail ? (
          <InlineAlertBanner
            severity="error"
            title={t('providers.connectionTestFailedTitle')}
            message={connState.detail}
          />
        ) : connState?.ok && connState.detail ? (
          <InlineAlertBanner
            severity="info"
            title={t('providers.connectionTestSuccessTitle')}
            message={connState.detail}
          />
        ) : undefined
      }
    >
      {provider ? (
        <>
          <DetailSection
            title={t('providers.detail.sectionConfig')}
            count={publicEntries.length + secretKeys.length}
            isEmpty={publicEntries.length === 0 && secretKeys.length === 0}
            emptyMessage={t('providers.detail.noConfigValues')}
          >
            <DetailList>
              {publicEntries.map(([key, val]) => (
                <DetailRow key={key} label={fieldLabelByKey.get(key) ?? key} value={val} copyable />
              ))}
              {secretKeys.map((key) => (
                <DetailRow key={key} label={fieldLabelByKey.get(key) ?? key}>
                  <StatusBadge variant="active" size="sm" label={t('providers.secretConfiguredBadge')} />
                </DetailRow>
              ))}
            </DetailList>
          </DetailSection>

          <DetailSection
            title={t('providers.detail.sectionBoundNodes')}
            count={boundNodes.length}
            isEmpty={boundNodes.length === 0}
            emptyMessage={t('providers.detail.noBoundNodes')}
          >
            <DetailEntityLinkList items={nodeItems} onNavigate={onClose} />
          </DetailSection>

          <DetailSection title={t('providers.detail.sectionMeta')}>
            <DetailList>
              <DetailRow
                label={t('providers.detail.fieldCategory')}
                value={provider.category.toUpperCase()}
                mono
              />
              <DetailRow
                label={t('providers.detail.tileLastTested')}
                value={provider.last_test_at ? formatUtcTimestamp(provider.last_test_at) : t('common.never')}
                mono={Boolean(provider.last_test_at)}
              />
              <DetailRow
                label={t('providers.detail.fieldCreated')}
                value={formatUtcTimestamp(provider.created_at)}
                mono
              />
              <DetailRow
                label={t('providers.detail.fieldUpdated')}
                value={formatUtcTimestamp(provider.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
