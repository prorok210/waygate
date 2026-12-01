import type { DeepStringify } from '../../types';
import type { adminsEn } from '../en/admins';

export const adminsRu = {
  title: 'Администраторы',
  subtitle: 'Управление учётными записями администраторов консоли и сброс паролей',
  createAdmin: 'Добавить администратора',
  resetPassword: 'Сбросить пароль',
  emptyTitle: 'Учётные записи администраторов не найдены',
} as const satisfies DeepStringify<typeof adminsEn>;
