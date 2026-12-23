import type { DeepStringify } from '../../types';
import type { clusterEn } from '../en/cluster';

export const clusterRu = {
  pendingBar: {
    title: 'Есть неприменённые изменения ядер',
    summaryDisruptive:
      '{{count}} узел ожидает применения ({{disruptive}} с перезапуском/перезагрузкой ядра и разрывом соединений)',
    summaryDisruptiveFew:
      '{{count}} узла ожидают применения ({{disruptive}} с перезапуском/перезагрузкой ядра и разрывом соединений)',
    summaryDisruptivePlural:
      '{{count}} узлов ожидают применения ({{disruptive}} с перезапуском/перезагрузкой ядра и разрывом соединений)',
    summaryGraceful: '{{count}} узел ожидает мягкой перезагрузки HAProxy (без обрыва соединений)',
    summaryGracefulFew: '{{count}} узла ожидают мягкой перезагрузки HAProxy (без обрыва соединений)',
    summaryGracefulPlural: '{{count}} узлов ожидают мягкой перезагрузки HAProxy (без обрыва соединений)',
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
    showDiff: 'Показать diff',
    hideDiff: 'Скрыть diff',
    diffLoading: 'Загрузка diff конфигурации…',
    diffError: 'Не удалось загрузить diff конфигурации узла.',
    diffNoChanges: 'Сгенерированная конфигурация совпадает с развёрнутым хэшем.',
    diffTruncated: 'Предпросмотр сокращён — откройте редактор ядра для полного diff.',
    diffOpenEditor: 'Открыть редактор ядра',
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
      observed_drift: 'Конфигурация на диске отличается от целевой',
    },
    toastSuccessTitle: 'Изменения применены',
    toastSuccessDescriptionOne: 'Конфигурация обновлена на {{count}} узле.',
    toastSuccessDescriptionFew: 'Конфигурация обновлена на {{count}} узлах.',
    toastSuccessDescription: 'Конфигурация обновлена на {{count}} узлах.',
    toastErrorTitle: 'Ошибка применения',
  },
} as const satisfies DeepStringify<typeof clusterEn>;
