import type { Schemas } from '@/api/types';
import { formatDateTime } from '@/common/format';
import {
  Button,
  DetailList,
  DetailRow,
  DetailSection,
  EntityDetailDrawer,
  Pill,
  StatusBadge,
} from '@/common/ui';
import { useI18n } from '@/i18n';

export interface AdminDetailDrawerProps {
  admin: Schemas['AdminDTO'] | null;
  isSelf?: boolean;
  onClose: () => void;
  onResetPassword: (admin: Schemas['AdminDTO']) => void;
}

export function AdminDetailDrawer({
  admin,
  isSelf = false,
  onClose,
  onResetPassword,
}: AdminDetailDrawerProps) {
  const { t } = useI18n();
  const roleLabel = admin ? t(`admins.roles.${admin.role}`) : '';
  const roleDesc = admin ? t(`admins.roles.${admin.role}Desc`) : '';

  return (
    <EntityDetailDrawer
      open={Boolean(admin)}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={480}
      title={admin?.username ?? ''}
      subtitle={admin ? `#${admin.id}` : undefined}
      testId="admin-detail-drawer"
      leadingActions={
        admin ? (
          <Button
            type="button"
            variant="secondary"
            size="md"
            onClick={() => {
              onClose();
              onResetPassword(admin);
            }}
          >
            {t('admins.resetPassword')}
          </Button>
        ) : undefined
      }
      badges={
        admin ? (
          <>
            <Pill size="sm" className="bg-capsule text-fg">
              {roleLabel}
            </Pill>
            {isSelf ? (
              <Pill size="sm" className="bg-accent-tint text-accent-signal">
                {t('admins.youBadge')}
              </Pill>
            ) : null}
            <StatusBadge
              variant={admin.totp_enabled ? 'active' : 'muted'}
              tone={admin.totp_enabled ? 'ok' : 'muted'}
              size="sm"
              label={admin.totp_enabled ? t('admins.twoFaEnabled') : t('admins.twoFaDisabled')}
            />
          </>
        ) : undefined
      }
    >
      {admin ? (
        <>
          <DetailSection title={t('admins.detail.sectionRoleScope')}>
            <p className="type-body m-0 text-fg-secondary">{roleDesc}</p>
          </DetailSection>

          <DetailSection title={t('admins.detail.sectionAccount')}>
            <DetailList>
              <DetailRow
                label={t('admins.detail.fieldCreated')}
                value={formatDateTime(admin.created_at)}
                mono
              />
              <DetailRow
                label={t('admins.detail.fieldUpdated')}
                value={formatDateTime(admin.updated_at)}
                mono
              />
            </DetailList>
          </DetailSection>
        </>
      ) : null}
    </EntityDetailDrawer>
  );
}
