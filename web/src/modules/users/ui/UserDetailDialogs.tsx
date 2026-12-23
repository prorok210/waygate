import type { Schemas } from '@/api/types';
import { ConfirmDialog } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';

export interface UserDetailDialogsProps {
  user: Schemas['UserDetailDTO'];
  disableConfirmOpen: boolean;
  onDisableConfirmOpenChange: (open: boolean) => void;
  togglingStatus: boolean;
  onConfirmDisableUser: () => Promise<void>;
  deleteUserConfirmOpen: boolean;
  onDeleteUserConfirmOpenChange: (open: boolean) => void;
  deletingUser: boolean;
  onConfirmDeleteUser: () => Promise<void>;
  rotateSubTarget: Schemas['SubscriptionDTO'] | null;
  onRotateSubTargetClear: () => void;
  rotatingToken: boolean;
  onConfirmRotateSub: () => Promise<void>;
  deleteSubTarget: Schemas['SubscriptionDTO'] | null;
  onDeleteSubTargetClear: () => void;
  deletingSub: boolean;
  onConfirmDeleteSub: () => Promise<void>;
}

export function UserDetailDialogs({
  user,
  disableConfirmOpen,
  onDisableConfirmOpenChange,
  togglingStatus,
  onConfirmDisableUser,
  deleteUserConfirmOpen,
  onDeleteUserConfirmOpenChange,
  deletingUser,
  onConfirmDeleteUser,
  rotateSubTarget,
  onRotateSubTargetClear,
  rotatingToken,
  onConfirmRotateSub,
  deleteSubTarget,
  onDeleteSubTargetClear,
  deletingSub,
  onConfirmDeleteSub,
}: UserDetailDialogsProps) {
  const { t } = useI18n();
  const plural = usePlural();

  return (
    <>
      <ConfirmDialog
        open={disableConfirmOpen}
        onOpenChange={onDisableConfirmOpenChange}
        variant="destructive"
        title={t('users.detail.disableDialogTitle', { username: user.username })}
        description={t('users.detail.disableDialogDesc')}
        confirmLabel={t('users.detail.disableUser')}
        cancelLabel={t('common.cancel')}
        loading={togglingStatus}
        onConfirm={onConfirmDisableUser}
      />

      <ConfirmDialog
        open={deleteUserConfirmOpen}
        onOpenChange={onDeleteUserConfirmOpenChange}
        variant="destructive"
        title={t('users.detail.deleteDialogTitle', { username: user.username })}
        description={plural(user.subscriptions_count, {
          one: t('users.detail.deleteDialogDescOne', { username: user.username }),
          few: t('users.detail.deleteDialogDescFew', { username: user.username }),
          many: t('users.detail.deleteDialogDesc', { username: user.username }),
          other: t('users.detail.deleteDialogDesc', { username: user.username }),
        })}
        confirmLabel={t('users.detail.deleteUser')}
        cancelLabel={t('common.cancel')}
        loading={deletingUser}
        onConfirm={onConfirmDeleteUser}
      />

      <ConfirmDialog
        open={rotateSubTarget !== null}
        onOpenChange={(next) => {
          if (!next) onRotateSubTargetClear();
        }}
        variant="destructive"
        title={
          rotateSubTarget
            ? t('users.accordion.rotateTitle', { name: rotateSubTarget.name })
            : t('users.accordion.rotateTitleFallback')
        }
        description={t('users.accordion.rotateDesc')}
        confirmLabel={t('subscriptions.rotateToken')}
        cancelLabel={t('common.cancel')}
        loading={rotatingToken}
        onConfirm={onConfirmRotateSub}
      />

      <ConfirmDialog
        open={deleteSubTarget !== null}
        onOpenChange={(next) => {
          if (!next) onDeleteSubTargetClear();
        }}
        variant="destructive"
        title={
          deleteSubTarget
            ? t('users.detail.deleteSubTitle', { name: deleteSubTarget.name })
            : t('users.detail.deleteSubFallback')
        }
        description={t('users.detail.deleteSubDesc')}
        confirmLabel={t('subscriptions.deleteDialog.confirm')}
        cancelLabel={t('common.cancel')}
        loading={deletingSub}
        onConfirm={onConfirmDeleteSub}
      />
    </>
  );
}
