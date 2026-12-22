import { authEn } from './auth';
import { commonEn } from './common';
import { navEn } from './nav';

export const enCore = {
  common: commonEn,
  auth: authEn,
  nav: navEn,
} as const;
