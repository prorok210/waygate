import type { DeepStringify } from '../../types';
import type { auditEn } from '../en/audit';

export const auditRu = {
  title: 'Журнал аудита',
  subtitle: 'Хронологическая запись ручных и автоматических изменений конфигурации',
  filterActor: 'Инициатор',
  filterAction: 'Действие',
  filterTargetKind: 'Тип объекта',
  filterTargetId: 'ID объекта',
  inspect: 'Подробнее',
  emptyTitle: 'Записей аудита по текущим фильтрам не найдено.',
} as const satisfies DeepStringify<typeof auditEn>;
