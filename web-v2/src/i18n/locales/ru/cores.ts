import type { DeepStringify } from '../../types';
import type { coresEn } from '../en/cores';

export const coresRu = {
  title: 'Ядра и шаблоны',
  subtitle: 'Зарегистрированные драйверы ядер, распределение по узлам и шаблоны клиентов',
  templateSettings: 'Настройки шаблонов',
  driversTitle: 'Драйверы ядер',
  matrixTitle: 'Распределение ядер по узлам',
  templatesTitle: 'Шаблоны и параметры по умолчанию',
  openConfig: 'Настроить',
  noDrivers: 'Сервер управления не вернул список драйверов ядер.',
  noNodes: 'Узлы пока не назначены.',
} as const satisfies DeepStringify<typeof coresEn>;
