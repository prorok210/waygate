import type { DeepStringify } from '../../types';
import type { settingsEn } from '../en/settings';

export const settingsRu = {
  title: 'Настройки системы',
  subtitle: 'Настройка базового URL подписок, параметров ядер, уведомлений Telegram и резервных копий',
  tabs: {
    general: 'Общие',
    core: 'Ядра и шаблоны',
    telegram: 'Telegram',
    subPage: 'Страница подписки',
    backup: 'Резервная копия',
  },
  downloadBackup: 'Скачать резервную копию',
  testNotification: 'Отправить тестовое уведомление',
} as const satisfies DeepStringify<typeof settingsEn>;
