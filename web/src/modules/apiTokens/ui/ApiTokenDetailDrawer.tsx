import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  CopyableValue,
  DetailList,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  Pill,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { getApiTokenStatus } from '../model/apiTokenUtils';

export interface ApiTokenDetailDrawerProps {
  token: Schemas['APITokenDTO'] | null;
  onClose: () => void;
  onRevoke: (token: Schemas['APITokenDTO']) => void;
}

export function ApiTokenDetailDrawer({ token, onClose, onRevoke }: ApiTokenDetailDrawerProps) {
  const { t } = useI18n();
  const status = token ? getApiTokenStatus(token) : 'active';
  const isRevoked = Boolean(token?.revoked_at);

  return (
    <EntityDetailDrawer
      open={Boolean(token)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={token?.name ?? ''}
      testId="api-token-detail-drawer"
      leadingActions={
        token && !isRevoked ? (
          <Button
            type="button"
            variant="danger-outline"
            size="md"
            onClick={() => {
              onClose();
              onRevoke(token);
            }}
          >
            {t('apiTokens.revoke')}
          </Button>
        ) : undefined
      }
      badges={
        token ? (
          <>
            {status === 'revoked' ? (
              <StatusBadge variant="muted" tone="crit" size="sm" label={t('apiTokens.status.revoked')} />
            ) : status === 'expired' ? (
              <StatusBadge variant="degraded" size="sm" label={t('apiTokens.status.expired')} />
            ) : (
              <StatusBadge variant="active" tone="ok" size="sm" label={t('apiTokens.status.active')} />
            )}
            <Pill size="sm" className="bg-capsule text-fg-secondary">
              {t(`apiTokens.roles.${token.role}`)}
            </Pill>
          </>
        ) : undefined
      }
    >
      {token ? (
        <>
          <DetailSection title={t('apiTokens.detail.sectionOverview')}>
            <DetailList>
              <DetailRow
                label={t('apiTokens.detail.fieldPrefix')}
                value={token.token_prefix}
                copyDisplay={`${token.token_prefix}…`}
                copyable
              />
              <DetailRow
                label={t('apiTokens.detail.fieldCreated')}
                value={formatDateTime(token.created_at)}
                mono
              />
              <DetailRow
                label={t('apiTokens.columns.lastUsed')}
                value={token.last_used_at ? formatDateTime(token.last_used_at) : t('apiTokens.neverUsed')}
                mono={Boolean(token.last_used_at)}
              />
              <DetailRow
                label={t('apiTokens.columns.expires')}
                value={token.expires_at ? formatDateTime(token.expires_at) : t('apiTokens.noExpiry')}
                mono={Boolean(token.expires_at)}
              />
              {token.revoked_at ? (
                <DetailRow
                  label={t('apiTokens.detail.fieldRevokedAt')}
                  value={formatDateTime(token.revoked_at)}
                  mono
                />
              ) : null}
            </DetailList>
          </DetailSection>

          <DetailSection title={t('apiTokens.detail.sectionScopes')} count={token.scopes.length}>
            <div className="flex flex-wrap gap-1.5">
              {token.scopes.map((scope) => (
                <Pill key={scope} size="sm" translate="no" className="mono bg-capsule text-fg">
                  {scope}
                </Pill>
              ))}
            </div>
          </DetailSection>

          <DetailSection
            title={t('apiTokens.detail.sectionCidrs')}
            count={token.allowed_cidrs.length > 0 ? token.allowed_cidrs.length : undefined}
            isEmpty={token.allowed_cidrs.length === 0}
            emptyMessage={t('apiTokens.anyIp')}
          >
            <div className="flex flex-wrap gap-2">
              {token.allowed_cidrs.map((cidr) => (
                <CopyableValue key={cidr} value={cidr} className="rounded-sm bg-input px-2 py-1 text-fg" />
              ))}
            </div>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
