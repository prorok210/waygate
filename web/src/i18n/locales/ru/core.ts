import { authRu } from './auth';
import { commonRu } from './common';
import { navRu } from './nav';

export const ruCore = {
  common: commonRu,
  auth: authRu,
  nav: navRu,
} as const;
