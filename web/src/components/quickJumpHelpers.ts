export interface QuickJumpFilterable {
  id: string;
  label: string;
  groupLabel: string;
  keywords?: readonly string[];
}

export function filterQuickJumpItems<T extends QuickJumpFilterable>(
  items: readonly T[],
  rawQuery: string
): T[] {
  const trimmed = rawQuery.trim().toLocaleLowerCase();
  if (!trimmed) {
    return [...items];
  }
  const tokens = trimmed.split(/\s+/).filter(Boolean);
  return items.filter((item) => {
    const haystack = [item.id, item.label, item.groupLabel, ...(item.keywords ?? [])]
      .join(" ")
      .toLocaleLowerCase();
    return tokens.every((token) => haystack.includes(token));
  });
}

export function stepQuickJumpIndex(current: number, length: number, delta: 1 | -1): number {
  if (length <= 0) {
    return -1;
  }
  if (current < 0 || current >= length) {
    return delta > 0 ? 0 : length - 1;
  }
  return (current + delta + length) % length;
}
