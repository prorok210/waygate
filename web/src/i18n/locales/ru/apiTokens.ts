import type { DeepStringify } from '../../types';
import type { apiTokensEn } from '../en/apiTokens';

export const apiTokensRu = {
  title: 'API-токены',
  subtitle:
    'Токены доступа с областями прав (wg_pat_…) для автоматизации и CI. Хранятся только в виде хеша и показываются один раз при создании.',
  restrictionsNotice:
    'API-токенам строго запрещён доступ к аутентификации, TOTP, администраторам, управлению токенами, системным настройкам, отзыву PKI и raw/template-конфигам узлов.',
  createToken: 'Создать токен',
  revoke: 'Отозвать',
  cancel: 'Отмена',
  anyIp: 'Любой IP',
  neverUsed: 'Не использовался',
  noExpiry: 'Без срока',
  tableTitle: 'Выпущенные API-токены',
  ownerOnlyTitle: 'Требуется роль владельца',
  ownerOnlyDescription: 'Просматривать, выпускать и отзывать API-токены могут только владельцы.',
  loadError: 'Не удалось загрузить API-токены.',
  emptyTitle: 'API-токены не созданы',
  emptyDescription: 'Выпустите токен с минимальными правами для программного доступа.',
  revokeAria: 'Отозвать API-токен {{name}}',
  status: {
    active: 'Активен',
    expired: 'Истёк',
    revoked: 'Отозван',
  },
  columns: {
    name: 'Название / префикс',
    scopes: 'Права (scopes)',
    cidrs: 'Разрешённые CIDR',
    status: 'Статус',
    lastUsed: 'Последнее использование',
    expires: 'Истекает',
    actions: 'Действия',
  },
  scopeGroups: {
    nodes: 'Узлы',
    chains: 'Цепочки и шлюзы',
    users: 'Пользователи',
    subscriptions: 'Подписки и зеркала',
    ops: 'Операции',
  },
  expiry: {
    '30': '30 дней',
    '90': '90 дней',
    '180': '180 дней',
    '365': '1 год',
    never: 'Бессрочно',
  },
  createDialog: {
    title: 'Создать API-токен',
    description: 'Выпуск токена wg_pat_… с минимальными правами. Требуется недавнее подтверждение личности.',
    closeAria: 'Закрыть окно создания API-токена',
    nameLabel: 'Название токена',
    nameHelper: 'Понятная метка для автоматизации (1–64 символа).',
    namePlaceholder: 'ci-cluster-sync…',
    expiryLabel: 'Срок действия',
    expiryHelper: 'Когда токен истечёт автоматически.',
    scopesLabel: 'Области доступа (scopes)',
    scopesHelper: 'Выберите только минимально необходимые разрешения.',
    cidrsLabel: 'Разрешённые IP / CIDR',
    cidrsHelper:
      'По одному IP или CIDR на строку или через запятую (например, 198.51.100.0/24). Пусто — любой IP.',
    cidrsPlaceholder: '198.51.100.0/24\n2001:db8::/48',
    submitLabel: 'Сгенерировать токен',
    fallbackError: 'Не удалось создать API-токен.',
  },
  revealDialog: {
    title: 'Сохраните API-токен',
    description:
      'Скопируйте токен «{{name}}» сейчас. В целях безопасности открытое значение больше никогда не будет показано.',
    tokenLabel: 'API-токен (показывается один раз)',
    copy: 'Копировать токен',
    copied: 'Скопировано',
    copiedAnnouncement: 'API-токен скопирован в буфер обмена.',
    ackLabel: 'Я скопировал(а) и надёжно сохранил(а) этот API-токен',
    done: 'Готово',
  },
  revokeDialog: {
    title: 'Отозвать API-токен',
    description:
      'Отозвать токен «{{name}}» ({{prefix}}…)? Все запросы с этим токеном немедленно начнут получать ошибку 401.',
    confirmLabel: 'Отозвать токен',
    fallbackError: 'Не удалось отозвать API-токен.',
  },
  validation: {
    nameRequired: 'Укажите название токена.',
    nameLength: 'Название токена не должно превышать 64 символа.',
    scopesRequired: 'Выберите хотя бы одну область доступа.',
    invalidCidr: 'Введите корректные IPv4/IPv6-адреса или CIDR-подсети (кроме /0).',
  },
  toasts: {
    createdTitle: 'API-токен выпущен',
    createdDescription: 'Токен «{{name}}» готов. Сохраните его перед закрытием окна.',
    revokedTitle: 'API-токен отозван',
    revokedDescription: 'Токен «{{name}}» немедленно отозван.',
  },
} as const satisfies DeepStringify<typeof apiTokensEn>;
