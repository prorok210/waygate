import { useEffect, useRef } from 'react';
import { useNavigate, useRouter } from '@tanstack/react-router';
import { formatLocationHref, parseRouterTarget } from '@/common/router';

export function useRouterRedirect(to: string, replace = true): void {
  const navigate = useNavigate();
  const router = useRouter();
  const lastTargetRef = useRef<string | null>(null);

  useEffect(() => {
    if (lastTargetRef.current === to) return;
    lastTargetRef.current = to;
    if (formatLocationHref(router.state.location) === to) return;
    void navigate({ ...parseRouterTarget(to), replace });
  }, [navigate, replace, router, to]);
}
