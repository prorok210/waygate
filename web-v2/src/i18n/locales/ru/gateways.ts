import type { DeepStringify } from '../../types';
import type { gatewaysEn } from '../en/gateways';

export const gatewaysRu = {
  title: 'Внешние шлюзы',
  subtitle: 'Управление внешними upstream-шлюзами для выходных хопов цепочек',
  add: 'Добавить шлюз',
  probe: 'Проверить',
  emptyTitle: 'Внешние шлюзы не настроены',
  emptyDescription: 'Добавьте внешний шлюз для маршрутизации транзитного трафика.',
} as const satisfies DeepStringify<typeof gatewaysEn>;
