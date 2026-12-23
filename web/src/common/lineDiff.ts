export interface DiffLine {
  type: 'same' | 'add' | 'del';
  candidateLineNo: number | null;
  deployedLineNo: number | null;
  text: string;
}

export function computeLineDiff(candidateText: string, deployedText: string): DiffLine[] {
  const leftLines = candidateText ? candidateText.split('\n') : [];
  const rightLines = deployedText ? deployedText.split('\n') : [];

  if (leftLines.length * rightLines.length > 2_500_000) {
    const maxLen = Math.max(leftLines.length, rightLines.length);
    const out: DiffLine[] = [];
    for (let i = 0; i < maxLen; i += 1) {
      const l = leftLines[i];
      const r = rightLines[i];
      if (l !== undefined && r !== undefined && l === r) {
        out.push({ type: 'same', candidateLineNo: i + 1, deployedLineNo: i + 1, text: l });
      } else {
        if (l !== undefined) {
          out.push({ type: 'add', candidateLineNo: i + 1, deployedLineNo: null, text: l });
        }
        if (r !== undefined) {
          out.push({ type: 'del', candidateLineNo: null, deployedLineNo: i + 1, text: r });
        }
      }
    }
    return out;
  }

  const m = leftLines.length;
  const n = rightLines.length;
  const dp: Uint32Array[] = Array.from({ length: m + 1 }, () => new Uint32Array(n + 1));

  for (let i = m - 1; i >= 0; i -= 1) {
    const row = dp[i]!;
    const nextRow = dp[i + 1]!;
    for (let j = n - 1; j >= 0; j -= 1) {
      if (leftLines[i] === rightLines[j]) {
        row[j] = 1 + (nextRow[j + 1] ?? 0);
      } else {
        row[j] = Math.max(nextRow[j] ?? 0, row[j + 1] ?? 0);
      }
    }
  }

  const diff: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < m && j < n) {
    if (leftLines[i] === rightLines[j]) {
      diff.push({ type: 'same', candidateLineNo: i + 1, deployedLineNo: j + 1, text: leftLines[i]! });
      i += 1;
      j += 1;
    } else if ((dp[i + 1]?.[j] ?? 0) >= (dp[i]?.[j + 1] ?? 0)) {
      diff.push({ type: 'add', candidateLineNo: i + 1, deployedLineNo: null, text: leftLines[i]! });
      i += 1;
    } else {
      diff.push({ type: 'del', candidateLineNo: null, deployedLineNo: j + 1, text: rightLines[j]! });
      j += 1;
    }
  }
  while (i < m) {
    diff.push({ type: 'add', candidateLineNo: i + 1, deployedLineNo: null, text: leftLines[i]! });
    i += 1;
  }
  while (j < n) {
    diff.push({ type: 'del', candidateLineNo: null, deployedLineNo: j + 1, text: rightLines[j]! });
    j += 1;
  }
  return diff;
}

export function extractCompactDiffLines(
  diff: readonly DiffLine[],
  contextLines = 2,
  maxLines = 80,
): { lines: DiffLine[]; truncated: boolean } {
  const changedIndices: number[] = [];
  diff.forEach((line, idx) => {
    if (line.type !== 'same') changedIndices.push(idx);
  });
  if (changedIndices.length === 0) {
    return { lines: [], truncated: false };
  }
  const keep = new Set<number>();
  for (const idx of changedIndices) {
    const start = Math.max(0, idx - contextLines);
    const end = Math.min(diff.length - 1, idx + contextLines);
    for (let k = start; k <= end; k += 1) keep.add(k);
  }
  const sorted = Array.from(keep).sort((a, b) => a - b);
  const selected = sorted.slice(0, maxLines).map((i) => diff[i]!);
  return { lines: selected, truncated: sorted.length > maxLines };
}
