import type { DeepStringify } from '../../types';
import type { overviewEn } from '../en/overview';

export const overviewRu = {
  title: 'Обзор кластера',
  subtitle: 'Состояние узлов, телеметрия трафика, алерты и недавний аудит',
  addNode: 'Добавить узел',
  runIpChecks: 'Проверить IP',
  kpiActiveNodes: 'Активные узлы',
  kpiThroughput: 'Трафик кластера',
  kpiSubscriptions: 'Активные подписки',
  kpiAlertsAttention: 'Алерты и внимание',
  needsAttention: 'Требует внимания',
  allClear: 'Все отслеживаемые сервисы работают штатно',
  fleetHealthTitle: 'Распределение узлов',
  liveFleetTitle: 'Состояние узлов',
  telemetryTitle: 'Телеметрия узла',
  recentAlerts: {
    title: 'Недавние алерты',
    viewAll: 'Открыть алерты',
    empty: 'Недавних алертов нет.',
  },
  recentAudit: {
    title: 'Недавние события аудита',
    viewAll: 'Весь журнал',
    empty: 'Записей аудита пока нет.',
  },
} as const satisfies DeepStringify<typeof overviewEn>;
