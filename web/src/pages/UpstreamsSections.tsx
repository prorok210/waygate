import { useState, type FormEvent } from "react";
import type { ProbeResultDTO, SlotDTO, SlotMode, UpstreamDTO } from "../api/types";
import { EditIcon, PlusIcon, UndoIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { Select, type SelectOption } from "../components/Select";
import { useI18n } from "../i18n";
import { NEW_PROFILE_VALUE } from "./upstreamsHelpers";
import { formatDateTime, formatRtt } from "../utils/format";

function slotModeBadge(mode: SlotMode): string {
  switch (mode) {
    case "direct":
      return "wg-badge-info";
    case "upstream":
      return "wg-badge-ok";
    case "blackhole":
      return "wg-badge-danger";
  }
}

function ProbeStatusCell({
  probeOk,
  probeRtt,
  probeIp,
  probeErr
}: {
  probeOk: boolean | null;
  probeRtt: number;
  probeIp: string | undefined;
  probeErr: string | undefined;
}) {
  const { t } = useI18n();
  if (probeOk === null) {
    return <span className="wg-badge">{t("upstreams.probeUntested")}</span>;
  }
  if (probeOk) {
    return (
      <div>
        <span className="wg-badge wg-badge-ok">
          {t("upstreams.probeOk", { rtt: formatRtt(probeRtt) })}
        </span>
        <div className="wg-mono wg-muted" style={{ marginTop: 3 }}>
          {probeIp || "—"}
        </div>
      </div>
    );
  }
  return (
    <div>
      <span className="wg-badge wg-badge-danger">{t("upstreams.probeFail")}</span>
      {probeErr ? (
        <div className="wg-muted" style={{ marginTop: 3 }}>
          {probeErr}
        </div>
      ) : null}
    </div>
  );
}

interface UpstreamRowProps {
  slotNum: number;
  upstream: UpstreamDTO;
  isActive: boolean;
  liveProbe?: ProbeResultDTO;
  busyKey: string | null;
  onProbe: (slotNum: number, upstreamId: number) => void;
  onApply: (slotNum: number, upstreamId: number) => void;
  onDelete: (slotNum: number, upstreamId: number) => void;
}

function UpstreamRow({
  slotNum,
  upstream,
  isActive,
  liveProbe,
  busyKey,
  onProbe,
  onApply,
  onDelete
}: UpstreamRowProps) {
  const { t } = useI18n();
  const probeOk = liveProbe ? liveProbe.ok : upstream.last_probe_ok;
  const probeRtt = liveProbe ? liveProbe.rtt_ms : upstream.last_probe_rtt_ms;
  const probeIp = liveProbe ? liveProbe.egress_ip : upstream.last_probe_egress_ip;
  const probeErr = liveProbe ? liveProbe.error : upstream.last_probe_error;

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{upstream.name}</strong>
          <span className="wg-badge wg-badge-info">{upstream.protocol}</span>
          {isActive ? (
            <span className="wg-badge wg-badge-ok">{t("upstreams.activeButton")}</span>
          ) : null}
        </div>
        <div className="wg-small wg-muted">
          #{upstream.id} · {formatDateTime(upstream.created_at)}
        </div>
      </td>
      <td className="wg-small wg-mono">
        {upstream.summary?.host
          ? `${String(upstream.summary.host)}:${String(upstream.summary.port ?? "")}`
          : "—"}
        {upstream.summary?.transport || upstream.summary?.security ? (
          <div className="wg-muted">
            {String(upstream.summary.transport ?? "")}{" "}
            {upstream.summary.security ? `/ ${String(upstream.summary.security)}` : ""}
          </div>
        ) : null}
      </td>
      <td className="wg-small">
        <ProbeStatusCell
          probeOk={probeOk}
          probeRtt={probeRtt}
          probeIp={probeIp}
          probeErr={probeErr}
        />
      </td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={busyKey === `probe-${upstream.id}`}
            onClick={() => onProbe(slotNum, upstream.id)}
          >
            {busyKey === `probe-${upstream.id}`
              ? t("upstreams.probingButton")
              : t("upstreams.probeButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            disabled={isActive || busyKey === `apply-${slotNum}-${upstream.id}`}
            onClick={() => onApply(slotNum, upstream.id)}
          >
            {t("upstreams.applyButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={isActive || busyKey === `del-${upstream.id}`}
            onClick={() => onDelete(slotNum, upstream.id)}
          >
            {t("common.delete")}
          </button>
        </div>
      </td>
    </tr>
  );
}

interface SlotCardProps {
  slot: SlotDTO;
  probeMap: Record<number, ProbeResultDTO>;
  busyKey: string | null;
  onRenameLabel: (slotNum: number, label: string) => Promise<void> | void;
  onAddUpstream: (slotNum: number) => void;
  onSwitchMode: (slotNum: number, mode: "direct" | "blackhole") => void;
  onRollback: (slotNum: number) => void;
  onProbe: (slotNum: number, upstreamId: number) => void;
  onApply: (slotNum: number, upstreamId: number) => void;
  onDelete: (slotNum: number, upstreamId: number) => void;
}

function SlotHistoryBadges({ history }: { history: SlotDTO["history"] }) {
  const { t } = useI18n();
  if (history.length === 0) {
    return null;
  }
  return (
    <div style={{ marginTop: 12 }}>
      <div className="wg-small wg-muted" style={{ marginBottom: 6 }}>
        {t("upstreams.historyLabel", { count: history.length })}
      </div>
      <div className="wg-kv">
        {history.slice(0, 6).map((h) => (
          <span key={h.id} className="wg-badge">
            #{h.id} {h.mode}
            {h.upstream_id !== null ? ` (#${h.upstream_id})` : ""} · {h.applied_by} ·{" "}
            {formatDateTime(h.applied_at)}
          </span>
        ))}
      </div>
    </div>
  );
}

function SlotCardHeader({
  slot,
  busyKey,
  onToggleRename,
  onAddUpstream,
  onSwitchMode,
  onRollback
}: {
  slot: SlotDTO;
  busyKey: string | null;
  onToggleRename: () => void;
  onAddUpstream: (slotNum: number) => void;
  onSwitchMode: (slotNum: number, mode: "direct" | "blackhole") => void;
  onRollback: (slotNum: number) => void;
}) {
  const { t } = useI18n();
  const isDirectReserved = slot.slot === 0;
  const fallbackTitle = isDirectReserved
    ? t("upstreams.defaultDirectTitle")
    : t("upstreams.defaultProfileTitle", { slot: slot.slot });
  const displayTitle = slot.label.trim() || fallbackTitle;
  const modeDisplay =
    slot.mode === "direct"
      ? t("upstreams.modeDirect")
      : slot.mode === "blackhole"
        ? t("upstreams.modeBlackhole")
        : t("upstreams.modeUpstream");

  return (
    <div className="wg-card-header">
      <div>
        <div className="wg-kv">
          <strong>{displayTitle}</strong>
          <span className={`wg-badge ${slotModeBadge(slot.mode)}`}>
            {t("upstreams.modeLabel", { mode: modeDisplay })}
          </span>
          {slot.active_upstream_id !== null ? (
            <span className="wg-badge wg-badge-ok">
              {t("upstreams.activeUpstreamBadge", { id: slot.active_upstream_id })}
            </span>
          ) : null}
        </div>
        <div className="wg-small wg-muted" style={{ marginTop: 4 }}>
          {t("upstreams.updatedAt", { time: formatDateTime(slot.updated_at) })}
        </div>
      </div>

      <div className="wg-btn-group">
        <button type="button" className="wg-btn wg-btn-sm" onClick={onToggleRename}>
          <EditIcon size={13} />
          {t("upstreams.renameLabel")}
        </button>
        {!isDirectReserved ? (
          <>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onAddUpstream(slot.slot)}
            >
              <PlusIcon size={14} />
              {t("common.add")}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === `mode-${slot.slot}-direct`}
              onClick={() => onSwitchMode(slot.slot, "direct")}
            >
              {t("upstreams.modeDirect")}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-danger wg-btn-sm"
              disabled={busyKey === `mode-${slot.slot}-blackhole`}
              onClick={() => onSwitchMode(slot.slot, "blackhole")}
            >
              {t("upstreams.modeBlackhole")}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={busyKey === `rollback-${slot.slot}`}
              onClick={() => onRollback(slot.slot)}
            >
              <UndoIcon size={14} />
              {t("upstreams.rollback")}
            </button>
          </>
        ) : null}
      </div>
    </div>
  );
}

export function SlotCard({
  slot,
  probeMap,
  busyKey,
  onRenameLabel,
  onAddUpstream,
  onSwitchMode,
  onRollback,
  onProbe,
  onApply,
  onDelete
}: SlotCardProps) {
  const { t } = useI18n();
  const [editingLabel, setEditingLabel] = useState(false);
  const [labelDraft, setLabelDraft] = useState(slot.label);
  const isDirectReserved = slot.slot === 0;

  async function handleLabelSubmit(event: FormEvent) {
    event.preventDefault();
    await onRenameLabel(slot.slot, labelDraft.trim());
    setEditingLabel(false);
  }

  return (
    <article className="wg-card" style={{ padding: 16 }}>
      <SlotCardHeader
        slot={slot}
        busyKey={busyKey}
        onToggleRename={() => {
          setLabelDraft(slot.label);
          setEditingLabel((prev) => !prev);
        }}
        onAddUpstream={onAddUpstream}
        onSwitchMode={onSwitchMode}
        onRollback={onRollback}
      />

      {editingLabel ? (
        <form
          className="wg-filters"
          style={{ marginBottom: 12 }}
          onSubmit={(e) => void handleLabelSubmit(e)}
        >
          <input
            aria-label={t("upstreams.renameLabel")}
            className="wg-input"
            value={labelDraft}
            onChange={(e) => setLabelDraft(e.target.value)}
            placeholder={t("upstreams.labelPlaceholder")}
          />
          <button
            type="submit"
            className="wg-btn wg-btn-primary wg-btn-sm"
            disabled={busyKey === `label-${slot.slot}`}
          >
            {t("upstreams.saveLabel")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => setEditingLabel(false)}
          >
            {t("common.cancel")}
          </button>
        </form>
      ) : null}

      {!isDirectReserved ? (
        <>
          {slot.upstreams.length === 0 ? (
            <div className="wg-empty" style={{ padding: "12px 8px" }}>
              {t("upstreams.noUpstreams")}
            </div>
          ) : (
            <div className="wg-table-wrap">
              <table className="wg-table">
                <thead>
                  <tr>
                    <th>{t("upstreams.colUpstream")}</th>
                    <th>{t("upstreams.colTarget")}</th>
                    <th>{t("upstreams.colProbe")}</th>
                    <th>{t("upstreams.colActions")}</th>
                  </tr>
                </thead>
                <tbody>
                  {slot.upstreams.map((up) => (
                    <UpstreamRow
                      key={up.id}
                      slotNum={slot.slot}
                      upstream={up}
                      isActive={slot.active_upstream_id === up.id && slot.mode === "upstream"}
                      liveProbe={probeMap[up.id]}
                      busyKey={busyKey}
                      onProbe={onProbe}
                      onApply={onApply}
                      onDelete={onDelete}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <SlotHistoryBadges history={slot.history} />
        </>
      ) : null}
    </article>
  );
}

interface AddUpstreamModalProps {
  open: boolean;
  slots: SlotDTO[];
  targetProfile: string;
  profileName: string;
  upstreamName: string;
  rawConfig: string;
  submitting: boolean;
  onTargetProfileChange: (val: string) => void;
  onProfileNameChange: (val: string) => void;
  onUpstreamNameChange: (val: string) => void;
  onRawConfigChange: (val: string) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function AddUpstreamModal({
  open,
  slots,
  targetProfile,
  profileName,
  upstreamName,
  rawConfig,
  submitting,
  onTargetProfileChange,
  onProfileNameChange,
  onUpstreamNameChange,
  onRawConfigChange,
  onClose,
  onSubmit
}: AddUpstreamModalProps) {
  const { t } = useI18n();
  const customSlots = slots.filter((s) => s.slot >= 1).sort((a, b) => a.slot - b.slot);
  const isNewProfile = targetProfile === NEW_PROFILE_VALUE;

  const profileOptions: SelectOption[] = [
    {
      value: NEW_PROFILE_VALUE,
      label: t("upstreams.createNewProfileOption"),
      badge: t("upstreams.createNewProfileBadge")
    },
    ...customSlots.map((slot) => ({
      value: String(slot.slot),
      label: slot.label.trim() || t("upstreams.defaultProfileTitle", { slot: slot.slot }),
      badge: `#${slot.slot}`
    }))
  ];

  return (
    <Modal open={open} title={t("upstreams.modalTitle")} onClose={onClose}>
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-field">
          <label htmlFor="wg-up-slot">{t("upstreams.fieldTargetProfile")}</label>
          <Select
            id="wg-up-slot"
            value={targetProfile}
            options={profileOptions}
            onChange={onTargetProfileChange}
          />
          {isNewProfile ? (
            <span className="wg-field-hint">{t("upstreams.fieldProfileNameHint")}</span>
          ) : null}
        </div>

        {isNewProfile ? (
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-up-profile-name">{t("upstreams.fieldProfileName")}</label>
              <input
                id="wg-up-profile-name"
                className="wg-input"
                maxLength={64}
                value={profileName}
                onChange={(e) => onProfileNameChange(e.target.value)}
                placeholder={t("upstreams.fieldProfileNamePlaceholder")}
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-up-name">{t("upstreams.fieldName")}</label>
              <input
                id="wg-up-name"
                className="wg-input"
                value={upstreamName}
                onChange={(e) => onUpstreamNameChange(e.target.value)}
                placeholder={t("upstreams.fieldNamePlaceholder")}
              />
            </div>
          </div>
        ) : (
          <div className="wg-field">
            <label htmlFor="wg-up-name">{t("upstreams.fieldName")}</label>
            <input
              id="wg-up-name"
              className="wg-input"
              value={upstreamName}
              onChange={(e) => onUpstreamNameChange(e.target.value)}
              placeholder={t("upstreams.fieldNamePlaceholder")}
            />
          </div>
        )}

        <div className="wg-field">
          <label htmlFor="wg-up-raw">{t("upstreams.fieldRawConfig")}</label>
          <textarea
            id="wg-up-raw"
            className="wg-textarea wg-mono"
            required
            value={rawConfig}
            onChange={(e) => onRawConfigChange(e.target.value)}
            placeholder={t("upstreams.fieldRawPlaceholder")}
          />
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={submitting}>
            {submitting ? t("common.saving") : t("upstreams.saveUpstream")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
