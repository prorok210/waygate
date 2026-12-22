import { useMemo, useRef } from 'react';
import type { KeyboardEvent, UIEvent } from 'react';
import { cn } from '@/common/cn';
import { tokenizeConfigLine } from '../../model/configSyntax';
import { renderSyntaxTokens } from './syntaxHighlight';

const INDENT = '  ';

export interface ConfigCodeEditorProps {
  id: string;
  value: string;
  configFormat?: string;
  onChange: (next: string) => void;
  placeholder?: string;
  hasError?: boolean;
  ariaLabel?: string;
}

function applySelectionNextFrame(el: HTMLTextAreaElement, start: number, end: number) {
  requestAnimationFrame(() => {
    el.selectionStart = start;
    el.selectionEnd = end;
  });
}

export function ConfigCodeEditor({
  id,
  value,
  configFormat = 'json',
  onChange,
  placeholder,
  hasError = false,
  ariaLabel,
}: ConfigCodeEditorProps) {
  const gutterRef = useRef<HTMLDivElement | null>(null);
  const highlightRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const lines = useMemo(() => value.split('\n'), [value]);
  const highlightedLines = useMemo(
    () => lines.map((line) => (line.length === 0 ? null : tokenizeConfigLine(line, configFormat))),
    [lines, configFormat],
  );

  const handleScroll = (event: UIEvent<HTMLTextAreaElement>) => {
    const { scrollTop, scrollLeft } = event.currentTarget;
    if (gutterRef.current) {
      gutterRef.current.scrollTop = scrollTop;
    }
    if (highlightRef.current) {
      highlightRef.current.scrollTop = scrollTop;
      highlightRef.current.scrollLeft = scrollLeft;
    }
  };

  const handleKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    const el = event.currentTarget;
    const { selectionStart, selectionEnd } = el;

    if (event.key === 'Escape') {
      el.blur();
      return;
    }

    if (event.key === 'Tab' && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();

      if (!event.shiftKey && selectionStart === selectionEnd) {
        const next = `${value.slice(0, selectionStart)}${INDENT}${value.slice(selectionEnd)}`;
        onChange(next);
        applySelectionNextFrame(el, selectionStart + INDENT.length, selectionStart + INDENT.length);
        return;
      }

      const lineStart = value.lastIndexOf('\n', selectionStart - 1) + 1;
      const effectiveEnd =
        selectionEnd > selectionStart && value[selectionEnd - 1] === '\n' ? selectionEnd - 1 : selectionEnd;
      const lineEndIdx = value.indexOf('\n', effectiveEnd);
      const blockEnd = lineEndIdx === -1 ? value.length : lineEndIdx;
      const block = value.slice(lineStart, blockEnd);
      const blockLines = block.split('\n');

      if (!event.shiftKey) {
        const indented = blockLines.map((line) => `${INDENT}${line}`).join('\n');
        const next = `${value.slice(0, lineStart)}${indented}${value.slice(blockEnd)}`;
        const addedTotal = blockLines.length * INDENT.length;
        onChange(next);
        applySelectionNextFrame(el, selectionStart + INDENT.length, selectionEnd + addedTotal);
        return;
      }

      let removedFromFirst = 0;
      let removedTotal = 0;
      const outdented = blockLines
        .map((line, index) => {
          let removed = 0;
          if (line.startsWith(INDENT)) {
            removed = INDENT.length;
          } else if (line.startsWith('\t') || line.startsWith(' ')) {
            removed = 1;
          }
          if (index === 0) removedFromFirst = removed;
          removedTotal += removed;
          return line.slice(removed);
        })
        .join('\n');

      if (removedTotal === 0) return;
      const next = `${value.slice(0, lineStart)}${outdented}${value.slice(blockEnd)}`;
      const nextStart = Math.max(lineStart, selectionStart - removedFromFirst);
      const nextEnd = Math.max(nextStart, selectionEnd - removedTotal);
      onChange(next);
      applySelectionNextFrame(el, nextStart, nextEnd);
      return;
    }

    if (event.key === 'Enter' && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      const lineStart = value.lastIndexOf('\n', selectionStart - 1) + 1;
      const beforeCursor = value.slice(lineStart, selectionStart);
      const leadingIndent = /^[\t ]*/.exec(beforeCursor)?.[0] ?? '';
      const trimmedBefore = beforeCursor.trimEnd();
      const charBefore = trimmedBefore.slice(-1);
      const charAfter = value.slice(selectionEnd).trimStart().slice(0, 1);
      const opensBlock = charBefore === '{' || charBefore === '[';
      const closesBlock =
        (charBefore === '{' && charAfter === '}') || (charBefore === '[' && charAfter === ']');

      if (closesBlock) {
        const inserted = `\n${leadingIndent}${INDENT}\n${leadingIndent}`;
        const next = `${value.slice(0, selectionStart)}${inserted}${value.slice(selectionEnd)}`;
        const caret = selectionStart + 1 + leadingIndent.length + INDENT.length;
        onChange(next);
        applySelectionNextFrame(el, caret, caret);
        return;
      }

      const extraIndent = opensBlock ? INDENT : '';
      const inserted = `\n${leadingIndent}${extraIndent}`;
      const next = `${value.slice(0, selectionStart)}${inserted}${value.slice(selectionEnd)}`;
      const caret = selectionStart + inserted.length;
      onChange(next);
      applySelectionNextFrame(el, caret, caret);
    }
  };

  return (
    <div
      data-testid="config-code-editor"
      className={cn(
        'flex h-[460px] min-h-[260px] w-full resize-y overflow-hidden rounded-md border bg-input transition-[border-color,box-shadow] duration-150',
        hasError
          ? 'border-crit focus-within:border-crit focus-within:ring-1 focus-within:ring-crit/35'
          : 'border-line-control focus-within:border-accent-signal focus-within:ring-1 focus-within:ring-accent-signal/35',
      )}
    >
      <div
        ref={gutterRef}
        aria-hidden="true"
        className="min-w-[3.25rem] shrink-0 overflow-hidden border-r border-line-divider bg-rail/60 py-3 pr-2.5 pl-2 text-right font-mono text-[0.8125rem] leading-6 text-fg-muted tabular-nums select-none"
      >
        {lines.map((_, idx) => (
          <div key={idx}>{idx + 1}</div>
        ))}
        <div className="h-6" />
      </div>

      <div className="relative h-full min-w-0 flex-1 overflow-hidden">
        <div
          ref={highlightRef}
          aria-hidden="true"
          translate="no"
          data-testid="config-code-highlight"
          className="pointer-events-none absolute inset-0 overflow-hidden px-3.5 py-3 font-mono text-[0.8125rem] leading-6 whitespace-pre text-fg"
        >
          <div className="min-w-max pr-6">
            {highlightedLines.map((tokens, idx) => (
              <div key={idx} className="min-h-6">
                {tokens ? renderSyntaxTokens(tokens, { disableItalic: true }) : '\u200B'}
              </div>
            ))}
            <div className="h-6" />
          </div>
        </div>

        <textarea
          ref={textareaRef}
          id={id}
          aria-label={ariaLabel}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onScroll={handleScroll}
          onKeyDown={handleKeyDown}
          placeholder={placeholder}
          wrap="off"
          spellCheck={false}
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="off"
          className="relative z-10 h-full w-full resize-none overflow-auto bg-transparent px-3.5 py-3 font-mono text-[0.8125rem] leading-6 whitespace-pre text-transparent caret-fg selection:bg-accent-signal/25 outline-none placeholder:text-fg-muted/70"
        />
      </div>
    </div>
  );
}
