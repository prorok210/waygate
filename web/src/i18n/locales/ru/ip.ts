import type { DeepStringify } from '../../types';
import type { ipEn } from '../en/ip';

export const ipRu = {
  checks: {
    nodeFallback: 'Узел #{{id}}',
    statusReachable: 'Доступен',
    statusFailed: 'Ошибка',
  },
  toasts: {
    checksZeroTitle: 'Проверки IP завершены (0 целей)',
    checksZeroDesc: 'Нет активных целей — включите рабочую цепочку на входном узле.',
    checksDoneTitle: 'Проверки IP завершены (проб: {{count}})',
    checksFailedDesc: 'Недоступных проб: {{failed}}.',
    checksAllOkDesc: 'Все проверенные IP доступны.',
    checksErrorTitle: 'Не удалось выполнить проверки IP',
  },
} as const satisfies DeepStringify<typeof ipEn>;
