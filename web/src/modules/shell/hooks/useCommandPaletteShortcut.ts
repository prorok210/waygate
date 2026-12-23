import { useEffect } from 'react';

export function useCommandPaletteShortcut(
  open: boolean,
  onOpenChange: (open: boolean) => void,
  enabled = true,
) {
  useEffect(() => {
    if (!enabled) return;
    const handleGlobalKey = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        const target = event.target as HTMLElement | null;
        const isEditable =
          target &&
          (target.tagName === 'INPUT' ||
            target.tagName === 'TEXTAREA' ||
            target.tagName === 'SELECT' ||
            target.isContentEditable);

        if (isEditable && !open) {
          return;
        }
        event.preventDefault();
        onOpenChange(!open);
      }
    };

    window.addEventListener('keydown', handleGlobalKey);
    return () => window.removeEventListener('keydown', handleGlobalKey);
  }, [open, onOpenChange, enabled]);
}
