import type { FormEvent } from "react";
import type { GatewayDTO, NodeDTO, ProbeResultDTO } from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select, type SelectOption } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime, formatRtt } from "../utils/format";
import type { GatewayFormState } from "./gatewaysHelpers";

function GatewayProbeCell({
  gateway,
  liveProbe,
  probing
}: {
  gateway: GatewayDTO;
  liveProbe?: ProbeResultDTO;
  probing: boolean;
}) {
  const { t } = useI18n();
  if (probing) {
    return <InlineActivityBadge label={t("gateways.probingButton")} />;
  }
  const probeOk = liveProbe ? liveProbe.ok : gateway.last_probe_ok;
  const probeRtt = liveProbe ? liveProbe.rtt_ms : gateway.last_probe_rtt_ms;
  const probeIp = liveProbe ? liveProbe.egress_ip : gateway.last_probe_egress_ip;
  const probeErr = liveProbe ? liveProbe.error : gateway.last_probe_error;

  if (probeOk === null) {
    return <span className="wg-badge">{t("gateways.probeUntested")}</span>;
  }
  if (probeOk) {
    return (
      <div>
        <span className="wg-badge wg-badge-ok">
          {t("gateways.probeOk", { rtt: formatRtt(probeRtt) })}
        </span>
        <div className="wg-mono wg-muted" style={{ marginTop: 3 }}>
          {probeIp || "—"}
        </div>
      </div>
    );
  }
  return (
    <div>
      <span className="wg-badge wg-badge-danger">{t("gateways.probeFail")}</span>
      {probeErr ? (
        <div className="wg-muted" style={{ marginTop: 3 }}>
          {probeErr}
        </div>
      ) : null}
    </div>
  );
}

function GatewayRow({
  gw,
  liveProbe,
  busyKey,
  onProbe,
  onEdit,
  onDelete
}: {
  gw: GatewayDTO;
  liveProbe?: ProbeResultDTO;
  busyKey: string | null;
  onProbe: (gw: GatewayDTO) => void;
  onEdit: (gw: GatewayDTO) => void;
  onDelete: (gw: GatewayDTO) => void;
}) {
  const { t } = useI18n();
  const isProbing = busyKey === `probe-${gw.id}`;
  return (
    <tr className={isProbing ? "is-row-active" : undefined}>
      <td>
        <div className="wg-kv">
          <strong>{gw.name}</strong>
          <span className="wg-badge wg-badge-info">{gw.protocol}</span>
        </div>
        <div className="wg-small wg-muted">
          #{gw.id} · {formatDateTime(gw.created_at)}
        </div>
      </td>
      <td className="wg-small wg-mono">
        {gw.summary?.host
          ? `${String(gw.summary.host)}:${String(gw.summary.port ?? "")}`
          : "—"}
        {gw.summary?.transport || gw.summary?.security ? (
          <div className="wg-muted">
            {String(gw.summary.transport ?? "")}{" "}
            {gw.summary.security ? `/ ${String(gw.summary.security)}` : ""}
          </div>
        ) : null}
      </td>
      <td className="wg-small">
        <GatewayProbeCell gateway={gw} liveProbe={liveProbe} probing={isProbing} />
      </td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("gateways.probeButton")} (${gw.name})`}
            disabled={busyKey === `probe-${gw.id}`}
            onClick={() => onProbe(gw)}
          >
            {busyKey === `probe-${gw.id}`
              ? t("gateways.probingButton")
              : t("gateways.probeButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("common.edit")} (${gw.name})`}
            onClick={() => onEdit(gw)}
          >
            {t("common.edit")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            aria-label={`${t("common.delete")} (${gw.name})`}
            disabled={busyKey === `del-${gw.id}`}
            onClick={() => onDelete(gw)}
          >
            {t("common.delete")}
          </button>
        </div>
      </td>
    </tr>
  );
}

export function GatewaysTableSection({
  gateways,
  nodes,
  probeNodeId,
  probeMap,
  loading,
  busyKey,
  onProbeNodeChange,
  onRefresh,
  onCreate,
  onProbe,
  onEdit,
  onDelete
}: {
  gateways: GatewayDTO[];
  nodes: NodeDTO[];
  probeNodeId: string;
  probeMap: Record<number, ProbeResultDTO>;
  loading: boolean;
  busyKey: string | null;
  onProbeNodeChange: (val: string) => void;
  onRefresh: () => void;
  onCreate: () => void;
  onProbe: (gw: GatewayDTO) => void;
  onEdit: (gw: GatewayDTO) => void;
  onDelete: (gw: GatewayDTO) => void;
}) {
  const { t } = useI18n();
  const probeNodeOptions: SelectOption[] = [
    { value: "", label: t("gateways.probeNodeAuto") },
    ...nodes.map((n) => ({
      value: String(n.id),
      label: n.name,
      badge: n.enabled ? undefined : t("common.disabled")
    }))
  ];

  return (
    <section className="wg-card" aria-label={t("gateways.title")}>
      <div className="wg-card-header">
        <div>
          <h2 className="wg-card-title">{t("gateways.title")}</h2>
          <p className="wg-card-subtitle">{t("gateways.subtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <Select
            id="wg-gw-probe-node"
            ariaLabel={t("gateways.probeNodeLabel")}
            autoWidth
            value={probeNodeId}
            options={probeNodeOptions}
            onChange={onProbeNodeChange}
          />
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={loading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {t("common.refresh")}
          </button>
          <button
            id="wg-gw-add-btn"
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={onCreate}
          >
            <PlusIcon size={14} />
            {t("gateways.addGateway")}
          </button>
        </div>
      </div>

      {gateways.length === 0 ? (
        <div className="wg-empty">{t("gateways.noGateways")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("gateways.colGateway")}</th>
                <th>{t("gateways.colEndpoint")}</th>
                <th>{t("gateways.colProbe")}</th>
                <th>{t("gateways.colActions")}</th>
              </tr>
            </thead>
            <tbody>
              {gateways.map((gw) => (
                <GatewayRow
                  key={gw.id}
                  gw={gw}
                  liveProbe={probeMap[gw.id]}
                  busyKey={busyKey}
                  onProbe={onProbe}
                  onEdit={onEdit}
                  onDelete={onDelete}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export function GatewayFormModal({
  open,
  form,
  saving,
  modalError,
  onChange,
  onClose,
  onSubmit
}: {
  open: boolean;
  form: GatewayFormState;
  saving: boolean;
  modalError: string | null;
  onChange: (next: GatewayFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  const isCreate = form.id === null;

  return (
    <Modal
      open={open}
      title={
        isCreate ? t("gateways.modalCreate") : t("gateways.modalEdit", { name: form.name })
      }
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}

        <div className="wg-field">
          <label htmlFor="wg-gw-name">{t("gateways.fieldName")}</label>
          <input
            id="wg-gw-name"
            className="wg-input"
            maxLength={128}
            required={!isCreate}
            value={form.name}
            onChange={(e) => onChange({ ...form, name: e.target.value })}
            placeholder={t("gateways.fieldNamePlaceholder")}
          />
        </div>

        <div className="wg-field">
          <label htmlFor="wg-gw-raw">{t("gateways.fieldRawConfig")}</label>
          <textarea
            id="wg-gw-raw"
            className="wg-textarea wg-mono"
            required={isCreate}
            value={form.raw_config}
            onChange={(e) => onChange({ ...form, raw_config: e.target.value })}
            placeholder={t("gateways.fieldRawPlaceholder")}
          />
          {!isCreate ? (
            <span className="wg-field-hint">{t("gateways.fieldRawConfigEditHint")}</span>
          ) : null}
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? t("common.saving") : t("gateways.saveGateway")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
