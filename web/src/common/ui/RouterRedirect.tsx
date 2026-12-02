import { useRouterRedirect } from '@/common/hooks/useRouterRedirect';

export interface RouterRedirectProps {
  to: string;
  replace?: boolean;
}

/**
 * Safe declarative redirect on top of `@tanstack/react-router`.
 * Navigates once per target href and avoids aborting in-flight transitions on parent re-renders.
 */
export function RouterRedirect({ to, replace = true }: RouterRedirectProps) {
  useRouterRedirect(to, replace);
  return null;
}
