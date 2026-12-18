import type { DeepStringify } from '../../types';
import type { clusterEn } from '../en/cluster';

export const clusterRu = {
  pendingBar: {
    title: 'Есть неприменённые изменения ядер',
    summaryDisruptive:
      '{{count}} узел ожидает применения ({{disruptive}} перезапустит/перезагрузит ядро с разрывом текущих соединений)',
    summaryDisruptivePlural:
      '{{count}} узла(ов) ожидают применения ({{disruptive}} перезапустят/перезагрузят ядро с разрывом соединений)',
    summaryGraceful: '{{count}} узел ожидает мягкой перезагрузки HAProxy (без обрыва соединений)',
    summaryGracefulPlural: '{{count}} узла(ов) ожидают мягкой перезагрузки HAProxy (без обрыва соединений)',
    moreNodes: 'и ещё {{count}}',
    reviewApply: 'Применить изменения',
  },
  applyModal: {
    title: 'Применить и перезапустить затронутые ядра',
    description:
      'Изменения уже сохранены в контрольной панели и будут применены в обратном топологическом порядке (exit → relay → entry).',
    orderCaption: 'Порядок применения ({{count}})',
    disruptiveWarning:
      'Перезапуск Xray или перезагрузка sing-box прерывает активные прокси-соединения на этих узлах на время рестарта.',
    gracefulInfo:
      'Запланированы только мягкие перезагрузки HAProxy — активные соединения не будут разорваны.',
    applyErrorTitle: 'Не удалось применить изменения',
    applyErrorFallback:
      'Ошибка применения изменений. Неприменённые узлы остались в очереди для повторной попытки.',
    previousErrorLabel: 'Последняя ошибка: {{error}}',
    emptyState: 'Все включённые узлы синхронизированы.',
    cancel: 'Отмена',
    confirm: 'Применить и перезапустить',
    confirmGraceful: 'Применить и перезагрузить',
    applying: 'Применение…',
    restartMode: {
      restart: 'Полный рестарт ядра',
      reload_disruptive: 'Перезагрузка с обрывом',
      reload_graceful: 'Мягкая перезагрузка',
    },
    reason: {
      not_applied: 'Требуется первичное применение',
      config_changed: 'Изменена структура конфигурации',
    },
    toastSuccessTitle: 'Изменения применены',
    toastSuccessDescription: 'Конфигурация обновлена на {{count}} узл(е/ах).',
    toastErrorTitle: 'Ошибка применения',
  },
} as const satisfies DeepStringify<typeof clusterEn>;
