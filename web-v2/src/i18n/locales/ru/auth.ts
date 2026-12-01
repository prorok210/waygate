import type { DeepStringify } from '../../types';
import type { authEn } from '../en/auth';

export const authRu = {
  title: 'waygate',
  subtitle: 'Консоль управления сетью',
  loginPrompt: 'Войдите под учётной записью оператора.',
  totpPrompt: 'Введите 6-значный код из приложения-аутентификатора или код восстановления.',
  usernameLabel: 'Имя пользователя',
  usernamePlaceholder: 'admin',
  passwordLabel: 'Пароль',
  signIn: 'Войти',
  signingIn: 'Вход…',
  totpLabel: 'Код подтверждения',
  verifyTotp: 'Подтвердить код',
  verifying: 'Проверка…',
  back: 'Назад ко входу',
  sessionExpired: 'Сессия завершена или истекла. Выполните вход снова.',
  authError: 'Ошибка аутентификации.',
  totpInvalid: 'Неверный код подтверждения 2FA.',
  bootConnecting: 'Подключение к серверу управления…',
  bootVerifying: 'Проверка сессии…',
  bootUnreachableTitle: 'Сервер управления недоступен',
  bootRetry: 'Повторить подключение',
  bootRetrying: 'Повтор…',
} as const satisfies DeepStringify<typeof authEn>;
