import { useCallback, useEffect, useState } from 'react';

export function useCombinedDirty(onDirtyChange: (dirty: boolean) => void) {
  const [generalDirty, setGeneralDirty] = useState(false);
  const [probeDirty, setProbeDirty] = useState(false);

  const combined = generalDirty || probeDirty;

  useEffect(() => {
    onDirtyChange(combined);
  }, [combined, onDirtyChange]);

  const onGeneralDirtyChange = useCallback((dirty: boolean) => {
    setGeneralDirty(dirty);
  }, []);

  const onProbeDirtyChange = useCallback((dirty: boolean) => {
    setProbeDirty(dirty);
  }, []);

  return { onGeneralDirtyChange, onProbeDirtyChange };
}
