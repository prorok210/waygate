import type { DeepStringify } from '../../types';
import type { subscriptionsEn } from '../en/subscriptions';

export const subscriptionsRu = {
  title: 'Подписки',
  subtitle: 'Управление токенами клиентских подписок, квотами, сроками действия и ссылками доставки',
  add: 'Добавить подписку',
  delivery: 'Доставка и QR',
  rotateToken: 'Обновить токен',
  unlimited: 'Безлимит',
  emptyTitle: 'Подписок пока нет',
  emptyDescription: 'Выпустите подписку для пользователя, чтобы получить ссылки VLESS, sing-box и Clash.',
} as const satisfies DeepStringify<typeof subscriptionsEn>;
