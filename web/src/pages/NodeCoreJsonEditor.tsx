import { useState } from "react";
import type { CoreSpecDTO, NodeConfigMode } from "../api/types";
import { AlertIcon, CheckIcon, CopyIcon, EyeIcon, RefreshIcon } from "../components/Icons";
import { useI18n } from "../i18n";
import { shortHash } from "../utils/format";
import { NodeCoreDiffView } from "./NodeCoreDiffView";
import {
  hasRedactedSecrets,
  isJsonEditorMode,
  resolveRenderedFilename,
  type CorePreviewMode
} from "./nodeCoreHelpers";
import { getNodeCoreMessages } from "./nodeCoreI18n";

export interface NodeCoreJsonEditorProps {
  coreType: string;
  configMode: NodeConfigMode;
  cores?: CoreSpecDTO[];
  coreConfigText: string;
  configTemplateText: string;
  jsonError: string | null;
  renderedConfig: string;
  renderedHash: string;
  deployedConfig: string;
  deployedHash: string;
  deployedFetchError?: string;
  previewMode: CorePreviewMode;
  onPreviewModeChange: (mode: CorePreviewMode) => void;
  onEditorTextChange: (nextText: string) => void;
  onFormatJson: () => void;
  onLoadFromRendered: () => void;
  onRefreshPreview: () => void;
  previewLoading: boolean;
  secretsMasked: boolean;
  revealBusy: boolean;
  onToggleRevealSecrets: () => void;
}

function EditorPreviewTabs({
  previewMode,
  renderedFilename,
  onPreviewModeChange
}: {
  previewMode: CorePreviewMode;
  renderedFilename: string;
  onPreviewModeChange: (mode: CorePreviewMode) => void;
}) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const items: Array<{ id: CorePreviewMode; label: string }> = [
    { id: "editor", label: msg.editor.viewEditor },
    { id: "rendered", label: `${msg.editor.viewRendered} (${renderedFilename})` },
    { id: "deployed", label: msg.editor.viewDeployed },
    { id: "diff", label: msg.editor.viewDiff }
  ];

  return (
    <div className="wg-infra-seg wg-segmented-wrap" role="tablist" aria-label="Config view">
      {items.map((item) => {
        const active = previewMode === item.id;
        return (
          <button
            key={item.id}
            id={`wg-core-preview-${item.id}`}
            type="button"
            role="tab"
            aria-selected={active}
            className={`wg-infra-seg-btn ${active ? "is-active" : ""}`.trim()}
            onClick={() => onPreviewModeChange(item.id)}
          >
            {item.label}
          </button>
        );
      })}
    </div>
  );
}

function EditorBufferView({
  configMode,
  isJson,
  activeEditorText,
  jsonError,
  renderedConfig,
  onEditorTextChange,
  onFormatJson,
  onLoadFromRendered
}: {
  configMode: NodeConfigMode;
  isJson: boolean;
  activeEditorText: string;
  jsonError: string | null;
  renderedConfig: string;
  onEditorTextChange: (nextText: string) => void;
  onFormatJson: () => void;
  onLoadFromRendered: () => void;
}) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const label =
    configMode === "managed"
      ? msg.editor.managedLabel
      : configMode === "template"
        ? msg.editor.templateLabel
        : msg.editor.rawLabel;

  return (
    <>
      <div className="wg-core-editor-toolbar">
        <div className="wg-kv">
          <label htmlFor="wg-core-json-textarea" className="wg-small">
            <strong>{label}</strong>
          </label>
          {isJson ? (
            jsonError ? (
              <span className="wg-infra-pill is-danger" data-testid="wg-core-json-status">
                {msg.editor.jsonInvalid}
              </span>
            ) : (
              <span className="wg-infra-pill is-healthy" data-testid="wg-core-json-status">
                <CheckIcon size={12} />
                {msg.editor.jsonValid}
              </span>
            )
          ) : null}
        </div>
        <div className="wg-core-editor-tools">
          {isJson ? (
            <button
              id="wg-core-format-json"
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={onFormatJson}
            >
              {msg.editor.formatJson}
            </button>
          ) : null}
          {configMode !== "managed" && renderedConfig ? (
            <button
              id="wg-core-load-rendered"
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={onLoadFromRendered}
            >
              {msg.editor.loadFromRendered}
            </button>
          ) : null}
        </div>
      </div>

      {configMode !== "managed" && !activeEditorText.trim() ? (
        <span className="wg-field-hint">{msg.editor.templateEmptyHint}</span>
      ) : null}

      <textarea
        id="wg-core-json-textarea"
        className={`wg-core-code-textarea ${isJson && jsonError ? "is-invalid" : ""}`.trim()}
        spellCheck={false}
        value={activeEditorText}
        onChange={(e) => onEditorTextChange(e.target.value)}
      />

      {isJson && jsonError ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span className="wg-mono">{jsonError}</span>
          </div>
        </div>
      ) : null}
    </>
  );
}

function ReadonlyConfigPane({
  title,
  hash,
  text,
  emptyNotice,
  errorNotice,
  copied,
  onCopy
}: {
  title: string;
  hash: string;
  text: string;
  emptyNotice: string;
  errorNotice?: string;
  copied: boolean;
  onCopy: (content: string) => void;
}) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);

  return (
    <>
      <div className="wg-core-editor-toolbar">
        <div className="wg-kv">
          <strong className="wg-small">{title}</strong>
          <span className="wg-infra-pill wg-mono">SHA-256: {shortHash(hash, 12)}</span>
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={!text}
          onClick={() => onCopy(text)}
        >
          <CopyIcon size={13} />
          {copied ? msg.editor.copied : msg.editor.copyConfig}
        </button>
      </div>

      {errorNotice ? (
        <div className="wg-banner wg-banner-warn" role="status">
          <div className="wg-banner-content">
            <AlertIcon size={15} />
            <span>{errorNotice}</span>
          </div>
        </div>
      ) : null}

      {text ? (
        <pre className="wg-core-code-view">{text}</pre>
      ) : (
        <div className="wg-empty">{emptyNotice}</div>
      )}
    </>
  );
}

export function NodeCoreJsonEditor(props: NodeCoreJsonEditorProps) {
  const { lang } = useI18n();
  const msg = getNodeCoreMessages(lang);
  const [copied, setCopied] = useState(false);

  const isJson = isJsonEditorMode(props.coreType, props.configMode, props.cores);
  const renderedFilename = resolveRenderedFilename(props.coreType, props.cores);
  const activeEditorText =
    props.configMode === "managed" ? props.coreConfigText : props.configTemplateText;

  const effectivelyMasked =
    props.secretsMasked ||
    hasRedactedSecrets(props.renderedConfig) ||
    hasRedactedSecrets(props.deployedConfig) ||
    hasRedactedSecrets(props.configTemplateText);

  function handleCopy(content: string) {
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      void navigator.clipboard.writeText(content).then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1800);
      });
    }
  }

  return (
    <div className="wg-core-json-panel">
      <div className="wg-core-editor-toolbar">
        <EditorPreviewTabs
          previewMode={props.previewMode}
          renderedFilename={renderedFilename}
          onPreviewModeChange={props.onPreviewModeChange}
        />

        <div className="wg-core-editor-tools">
          <span
            className={`wg-infra-pill ${effectivelyMasked ? "is-warn" : "is-info"}`.trim()}
          >
            {effectivelyMasked
              ? msg.editor.secretsMaskedBadge
              : msg.editor.secretsRevealedBadge}
          </span>
          <button
            id="wg-core-reveal-secrets"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={props.revealBusy}
            onClick={props.onToggleRevealSecrets}
          >
            <EyeIcon size={13} />
            {props.revealBusy
              ? msg.editor.revealingSecrets
              : props.secretsMasked
                ? msg.editor.revealSecrets
                : msg.editor.maskSecrets}
          </button>
          <button
            id="wg-core-refresh-preview"
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={props.previewLoading}
            onClick={props.onRefreshPreview}
          >
            <RefreshIcon size={13} />
            {props.previewLoading ? msg.editor.previewing : msg.editor.refreshPreview}
          </button>
        </div>
      </div>

      {props.previewMode === "editor" ? (
        <EditorBufferView
          configMode={props.configMode}
          isJson={isJson}
          activeEditorText={activeEditorText}
          jsonError={props.jsonError}
          renderedConfig={props.renderedConfig}
          onEditorTextChange={props.onEditorTextChange}
          onFormatJson={props.onFormatJson}
          onLoadFromRendered={props.onLoadFromRendered}
        />
      ) : null}

      {props.previewMode === "rendered" ? (
        <ReadonlyConfigPane
          title={`${msg.editor.renderedLabel} (${renderedFilename})`}
          hash={props.renderedHash}
          text={props.renderedConfig}
          emptyNotice={msg.editor.deployedUnavailable}
          copied={copied}
          onCopy={handleCopy}
        />
      ) : null}

      {props.previewMode === "deployed" ? (
        <ReadonlyConfigPane
          title={msg.editor.deployedLabel}
          hash={props.deployedHash}
          text={props.deployedConfig}
          emptyNotice={msg.editor.deployedUnavailable}
          errorNotice={props.deployedFetchError}
          copied={copied}
          onCopy={handleCopy}
        />
      ) : null}

      {props.previewMode === "diff" ? (
        <NodeCoreDiffView
          oldText={props.deployedConfig}
          newText={props.renderedConfig}
          deployedFetchError={props.deployedFetchError}
        />
      ) : null}
    </div>
  );
}
