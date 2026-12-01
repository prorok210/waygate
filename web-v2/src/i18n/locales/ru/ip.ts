import type { DeepStringify } from '../../types';
import type { ipEn } from '../en/ip';

export const ipRu = {
  title: 'Состояние IP и поэтапная ротация',
  subtitle: 'Мониторинг доступности внешних IP и безопасное управление поэтапной ротацией',
  runChecks: 'Запустить проверки IP',
  planRotation: 'Спланировать ротацию',
  oneClickRotate: 'Ротация в один клик',
  tabs: {
    checks: 'Проверки IP',
    rotations: 'Ротации',
  },
  emptyChecks: 'Проверок состояния IP пока нет.',
  emptyRotations: 'Ротаций IP пока не запланировано.',
} as const satisfies DeepStringify<typeof ipEn>;
