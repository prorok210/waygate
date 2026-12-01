import type { DeepStringify } from '../../types';
import type { accountEn } from '../en/account';

export const accountRu = {
  title: 'Безопасность аккаунта',
  subtitle: 'Смена пароля, управление двухфакторной аутентификацией и просмотр активных сессий',
  tabs: {
    security: 'Безопасность и 2FA',
    sessions: 'Активные сессии',
  },
  changePassword: 'Сменить пароль',
  enableTotp: 'Включить 2FA',
  disableTotp: 'Отключить 2FA',
  revokeOthers: 'Завершить остальные сессии',
} as const satisfies DeepStringify<typeof accountEn>;
