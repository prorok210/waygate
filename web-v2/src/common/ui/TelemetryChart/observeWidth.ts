export function observeElementWidth(element: HTMLElement, onWidth: (width: number) => void): () => void {
  const notify = (rawWidth: number) => {
    if (Number.isFinite(rawWidth) && rawWidth > 0) {
      onWidth(Math.round(rawWidth));
    }
  };

  notify(element.getBoundingClientRect().width);

  if (typeof ResizeObserver === 'undefined') {
    return () => undefined;
  }

  const observer = new ResizeObserver((entries) => {
    const entry = entries[0];
    if (!entry) return;
    const boxWidth = entry.contentRect?.width ?? 0;
    notify(boxWidth > 0 ? boxWidth : element.getBoundingClientRect().width);
  });
  observer.observe(element);

  return () => {
    observer.disconnect();
  };
}
