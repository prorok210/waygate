import type { DeepStringify } from '../../types';
import type { chainsEn } from '../en/chains';

export const chainsRu = {
  title: 'Многохоповые цепочки',
  subtitle: 'Сборка транзитных маршрутов через узлы кластера и внешние шлюзы',
  create: 'Создать цепочку',
  probeChain: 'Проверить цепочку',
  clientTermination: 'Терминация клиентов',
  moveUp: 'Вверх',
  moveDown: 'Вниз',
  removeHop: 'Удалить хоп',
  emptyTitle: 'Транзитные цепочки не настроены',
  emptyDescription: 'Создайте цепочку для маршрутизации клиентского трафика через релей и выходной узел.',
} as const satisfies DeepStringify<typeof chainsEn>;
