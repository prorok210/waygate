import type { DeepStringify } from '../../types';
import type { usersEn } from '../en/users';

export const usersRu = {
  title: 'Пользователи и подписки',
  subtitle: 'Управление учётными записями пользователей VPN, квотами трафика и подписками устройств',
  addUser: 'Добавить пользователя',
  addSubscription: 'Добавить подписку',
  emptyTitle: 'Пользователи ещё не созданы',
  emptyDescription: 'Создайте учётную запись пользователя, чтобы выпустить клиентские подписки VPN.',
} as const satisfies DeepStringify<typeof usersEn>;
