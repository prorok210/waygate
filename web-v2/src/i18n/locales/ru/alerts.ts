import type { DeepStringify } from '../../types';
import type { alertsEn } from '../en/alerts';

export const alertsRu = {
  title: 'Оповещения и инциденты',
  subtitle: 'Просмотр переходов оповещений, настройка пороговых правил и управление заглушками',
  newRule: 'Новое правило',
  newMute: 'Заглушить оповещение',
  tabs: {
    events: 'События',
    rules: 'Правила',
    mutes: 'Заглушки',
  },
  noActiveIncidents: 'Всё спокойно — активных инцидентов нет.',
  noMutes: 'Активных заглушек нет.',
} as const satisfies DeepStringify<typeof alertsEn>;
