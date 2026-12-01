import type { DeepStringify } from '../../types';
import type { providersEn } from '../en/providers';

export const providersRu = {
  title: 'Облачные и DNS-провайдеры',
  subtitle: 'Учётные данные для автоматического выделения IP и обновления DNS',
  add: 'Добавить провайдера',
  rotateCredentials: 'Обновить ключи',
  emptyTitle: 'Провайдеры не настроены',
  emptyDescription: 'Добавьте VM- или DNS-провайдера для поэтапной ротации IP.',
} as const satisfies DeepStringify<typeof providersEn>;
