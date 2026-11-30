import { useMemo, useState } from "react";
import { AlertIcon, CheckIcon } from "../components/Icons";
import { useI18n } from "../i18n";
import {
  buildSplitDiffRows,
  computeLineDiff,
  type DiffLayoutMode,
  type DiffLine
} from "./nodeCoreHelpers";
import { getNodeCoreMessages } from "./nodeCoreI18n";

export interface NodeCoreDiffViewProps {
  oldText: string;
  newText: string;
  oldLabel?: string;
  newLabel?: string;
  deployedFetchError?: string;
  initialLayout?: DiffLayoutMode;
}

function UnifiedDiffList({ lines }: { lines: DiffLine[] }) {
  return (
    <div className="wg-core-diff-box" data-diff-layout="unified">
      {lines.map((line, idx) => {
        const rowClass =
          line.kind === "add" ? "is-add" : line.kind === "remove" ? "is-remove" : "";
        const sign = line.kind === "add" ? "+" : line.kind === "remove" ? "-" : " ";
        return (
          <div
            key={`${idx}-${line.kind}`}
            className={`wg-core-diff-row ${rowClass}`.trim()}
            data-diff-kind={line.kind}
          >
            <span className="wg-core-diff-ln">{line.oldLine ?? ""}</span>
            <span className="wg-core-diff-ln">{line.newLine ?? ""}</span>
            <span className="wg-core-diff-sign">{sign}</span>
            <span className="wg-core-diff-code">{line.text || " "}</span>
          </div>
        );
      })}
    </div>
  );
}

function SplitDiffCell({ line, side }: { line: DiffLine | null; side: "left" | "right" }) {
  if (!line) {
    return (
      <div className="wg-core-diff-split-cell is-empty">
        <span className="wg-core-diff-ln" />
        <span className="wg-core-diff-sign" />
        <span className="wg-core-diff-code" />
      </div>
    );
  }
  const cellClass = line.kind === "add" ? "is-add" : line.kind === "remove" ? "is-remove" : "";
  const sign = line.kind === "add" ? "+" : line.kind === "remove" ? "-" : " ";
  const lineNo = side === "left" ? line.oldLine : line.newLine;
  return (
    <div className={`wg-core-diff-split-cell ${cellClass}`.trim()} data-diff-kind={line.kind}>
      <span className="wg-core-diff-ln">{lineNo ?? ""}</span>
      <span className="wg-core-diff-sign">{sign}</span>
      <span className="wg-core-diff-code">{line.text || " "}</span>
    </div>
  );
}

function SplitDiffList({ lines }: { lines: DiffLine[] }) {
  const rows = useMemo(() => buildSplitDiffRows(lines), [lines]);
  return (
    <div className="wg-core-diff-box" data-diff-layout="split">
      {rows.map((row, idx) => (
        <div key={idx} className="wg-core-diff-split">
          <SplitDiffCell line={row.left} side="left" />
          <SplitDiffCell line={row.right} side="right" />
        </div>
      ))}
    </div>
  );
}

export function NodeCoreDiffView({
  oldText,
  newText,
  oldLabel,
  newLabel,
  deployedFetchError,
  initialLayout = "unified"
}: NodeCoreDiffViewProps) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const [layout, setLayout] = useState<DiffLayoutMode>(initialLayout);
  const diff = useMemo(() => computeLineDiff(oldText, newText), [oldText, newText]);

  const leftHeading = oldLabel ?? msg.diff.deployedHeading;
  const rightHeading = newLabel ?? msg.diff.renderedHeading;

  return (
    <div className="wg-core-diff">
      <div className="wg-core-diff-bar">
        <div className="wg-core-diff-stats">
          <span className="wg-mono wg-small wg-muted">
            {leftHeading} → {rightHeading}
          </span>
          <span className="wg-infra-pill is-healthy wg-mono">
            +{diff.addedCount} {msg.diff.addedLabel}
          </span>
          <span className="wg-infra-pill is-danger wg-mono">
            -{diff.removedCount} {msg.diff.removedLabel}
          </span>
        </div>

        <div className="wg-infra-seg" role="group" aria-label="Diff layout">
          <button
            type="button"
            className={`wg-infra-seg-btn ${layout === "unified" ? "is-active" : ""}`.trim()}
            onClick={() => setLayout("unified")}
          >
            {msg.diff.unifiedMode}
          </button>
          <button
            type="button"
            className={`wg-infra-seg-btn ${layout === "split" ? "is-active" : ""}`.trim()}
            onClick={() => setLayout("split")}
          >
            {msg.diff.sideBySideMode}
          </button>
        </div>
      </div>

      {deployedFetchError ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{deployedFetchError}</span>
          </div>
        </div>
      ) : null}

      {!oldText.trim() && newText.trim() ? (
        <div className="wg-banner wg-banner-info" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{msg.diff.emptyDeployedNotice}</span>
          </div>
        </div>
      ) : null}

      {diff.identical ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <div className="wg-banner-content">
            <CheckIcon size={15} />
            <span>{msg.diff.identicalMessage}</span>
          </div>
        </div>
      ) : layout === "unified" ? (
        <UnifiedDiffList lines={diff.lines} />
      ) : (
        <SplitDiffList lines={diff.lines} />
      )}
    </div>
  );
}
