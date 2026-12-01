import type { DeepStringify } from '../../types';
import type { nodesEn } from '../en/nodes';

export const nodesRu = {
  title: 'Узлы',
  subtitle: 'Управление edge- и relay-узлами, конфигурацией ядер и телеметрией',
  addNode: 'Добавить узел',
  searchPlaceholder: 'Поиск узлов…',
  sync: 'Синхронизировать',
  restart: 'Перезапустить',
  reboot: 'Перезагрузить',
  deleteNode: 'Удалить узел',
  tabs: {
    overview: 'Обзор',
    config: 'Конфиг ядра',
    diagnostics: 'Диагностика хоста',
    ipProviders: 'IP и провайдеры',
    chains: 'Цепочки и топология',
  },
  configModes: {
    managed: 'Управляемый',
    template: 'Шаблон',
    raw: 'Сырой',
  },
  configViews: {
    form: 'Форма',
    json: 'JSON',
    diff: 'Diff',
  },
  formatJson: 'Форматировать JSON',
  validate: 'Проверить',
  saveAndApply: 'Сохранить и применить',
  generateRealityKeypair: 'Сгенерировать ключи REALITY',
  applyKeysToNode: 'Применить ключи к узлу',
  emptyTitle: 'Узлы пока не добавлены',
  emptyDescription: 'Добавьте первый узел Xray или HAProxy для управления топологией кластера.',
} as const satisfies DeepStringify<typeof nodesEn>;
