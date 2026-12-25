import type { Schemas } from '@/api/types';
import { Button, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';

export interface UserRowActionsProps {
  user: Schemas['UserDTO'];
  layout: 'desktop' | 'mobile';
  onAddSubscription: (userId: number) => void;
  onEdit: (user: Schemas['UserDTO']) => void;
  onDelete: (user: Schemas['UserDTO']) => void;
}

function EditRowIcon() {
  return (
    <svg
      width={14}
      height={14}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0"
    >
      <path d="M11.333 2a1.886 1.886 0 0 1 2.667 2.667L5.333 13.333 2 14l.667-3.333L11.333 2Z" />
    </svg>
  );
}

function DeleteRowIcon() {
  return (
    <svg
      width={14}
      height={14}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="shrink-0"
    >
      <path d="M2.5 4h11" />
      <path d="M6 4V2.75A.75.75 0 0 1 6.75 2h2.5a.75.75 0 0 1 .75.75V4" />
      <path d="M4 4l.667 9.25A.75.75 0 0 0 5.415 14h5.17a.75.75 0 0 0 .748-.75L12 4" />
    </svg>
  );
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
        <Button variant="ghost" size="sm" className="min-h-11" onClick={() => onEdit(user)}>
          {t('common.edit')}
        </Button>
        <Button variant="danger-ghost" size="sm" className="min-h-11" onClick={() => onDelete(user)}>
          {t('common.delete')}
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-nowrap items-center justify-end gap-1" onClick={(e) => e.stopPropagation()}>
      <Button
        variant="icon-only"
        size="sm"
        className="size-9 p-0 text-fg-secondary hover:text-accent-signal md:size-7"
        aria-label={t('users.addSubscriptionRow')}
        title={t('users.addSubscriptionRow')}
        onClick={() => onAddSubscription(user.id)}
      >
        <Plus size={14} />
      </Button>
      <Button
        variant="icon-only"
        size="sm"
        className="size-9 p-0 md:size-7"
        aria-label={t('common.edit')}
        title={t('common.edit')}
        onClick={() => onEdit(user)}
      >
        <EditRowIcon />
      </Button>
      <Button
        variant="danger-ghost"
        size="sm"
        className="size-9 p-0 md:size-7"
        aria-label={t('common.delete')}
        title={t('common.delete')}
        onClick={() => onDelete(user)}
      >
        <DeleteRowIcon />
      </Button>
    </div>
  );
}
