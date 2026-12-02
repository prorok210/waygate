import type { DeepStringify } from '../../types';
import type { liveEn } from '../en/live';

export const liveRu = {
  statusLive: 'Онлайн',
  statusConnecting: 'Подключение',
  statusReconnecting: 'Переподключение',
  statusPaused: 'Пауза',
  statusPolling: 'Опрос (15с)',
  pauseUpdates: 'Приостановить онлайн-обновление',
  resumeUpdates: 'Возобновить онлайн-обновление',
  reconnectNow: 'Переподключить поток событий',
  toggleAria: 'Включить или приостановить онлайн-обновление',
  announceLive: 'Поток событий реального времени подключён',
  announcePaused: 'Онлайн-обновления приостановлены',
  announceReconnecting: 'Переподключение к потоку событий',
  announcePolling: 'Поток событий недоступен, используется опрос каждые 15 секунд',
  syncWarningTitle: 'Предупреждение синхронизации узлов',
  syncWarningBody: 'Изменения сохранены, но часть узлов не синхронизировалась: {{detail}}',
} as const satisfies DeepStringify<typeof liveEn>;
