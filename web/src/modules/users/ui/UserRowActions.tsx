import type { Schemas } from '@/api/types';
import { Button, EditIcon, Plus, RowActionButton, RowActionsGroup, Trash } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface UserRowActionsProps {
  user: Schemas['UserDTO'];
  layout: 'desktop' | 'mobile';
  onAddSubscription: (userId: number) => void;
  onEdit: (user: Schemas['UserDTO']) => void;
  onDelete: (user: Schemas['UserDTO']) => void;
}

export function UserRowActions({ user, layout, onAddSubscription, onEdit, onDelete }: UserRowActionsProps) {
  const { t } = useI18n();
  if (layout === 'mobile') {
    return (
      <div className="flex flex-wrap items-center gap-1.5 pt-1" onClick={(e) => e.stopPropagation()}>
        <Button
          variant="secondary"
          size="sm"
          className="min-h-11 flex-1"
          leftIcon={<Plus size={13} />}
          onClick={() => onAddSubscription(user.id)}
        >
          {t('users.addSubscriptionRow')}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="min-h-11"
          leftIcon={<EditIcon size={13} />}
          onClick={() => onEdit(user)}
        >
          {t('common.edit')}
        </Button>
        <Button
          variant="danger-ghost"
          size="sm"
          className="min-h-11"
          leftIcon={<Trash size={13} />}
          onClick={() => onDelete(user)}
        >
          {t('common.delete')}
        </Button>
      </div>
    );
  }

  return (
    <RowActionsGroup>
      <RowActionButton
        icon={<Plus size={14} />}
        label={t('users.addSubscriptionRow')}
        className="text-fg-secondary hover:text-accent-signal"
        onClick={() => onAddSubscription(user.id)}
      />
      <RowActionButton icon={<EditIcon size={14} />} label={t('common.edit')} onClick={() => onEdit(user)} />
      <RowActionButton
        tone="danger"
        icon={<Trash size={14} />}
        label={t('common.delete')}
        onClick={() => onDelete(user)}
      />
    </RowActionsGroup>
  );
}
