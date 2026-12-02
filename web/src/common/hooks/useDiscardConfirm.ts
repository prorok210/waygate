import { useCallback, useState } from 'react';

export interface UseDiscardConfirmResult {
  confirmDiscardOpen: boolean;
  setConfirmDiscardOpen: (next: boolean) => void;
}

export function useDiscardConfirm(open: boolean, dirty: boolean): UseDiscardConfirmResult {
  const [pending, setPending] = useState(false);

  if ((!open || !dirty) && pending) {
    setPending(false);
  }

  const setConfirmDiscardOpen = useCallback(
    (next: boolean) => {
      setPending(next && open && dirty);
    },
    [open, dirty],
  );

  return {
    confirmDiscardOpen: open && dirty && pending,
    setConfirmDiscardOpen,
  };
}
