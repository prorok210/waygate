import type { FormEvent } from "react";
import type { GatewayDTO, NodeDTO, ProbeResultDTO } from "../api/types";
import { DropdownMenu, type DropdownMenuItem } from "../components/DropdownMenu";
import { CopyIcon, EditIcon, PlusIcon, RefreshIcon, SearchIcon } from "../components/Icons";
import { InlineActivityBadge } from "../components/InlineActivity";
import { Modal } from "../components/Modal";
import { Select, type SelectOption } from "../components/Select";
import { useI18n } from "../i18n";
import { formatDateTime, formatRtt } from "../utils/format";
import { formatGatewayEndpoint, type GatewayFormState } from "./gatewaysHelpers";

function GatewayProbeCell({
  gateway,
  liveProbe,
  probing
}: {
  gateway: GatewayDTO;
  liveProbe?: ProbeResultDTO;
  probing: boolean;
}) {
  const { t, lang } = useI18n();
  if (probing) {
    return <InlineActivityBadge label={t("gateways.probingButton")} />;
  }
  const probeOk = liveProbe ? liveProbe.ok : gateway.last_probe_ok;
  const probeRtt = liveProbe ? liveProbe.rtt_ms : gateway.last_probe_rtt_ms;
  const probeIp = liveProbe ? liveProbe.egress_ip : gateway.last_probe_egress_ip;
  const probeErr = liveProbe ? liveProbe.error : gateway.last_probe_error;

  if (probeOk === null) {
    return <span className="wg-ops-pill">{t("gateways.probeUntested")}</span>;
  }
  if (probeOk) {
    return (
      <div>
        <span className="wg-ops-pill wg-ops-pill-healthy wg-mono wg-tabular">
          <span className="wg-ops-pill-dot" aria-hidden="true" />
          {t("gateways.probeOk", { rtt: formatRtt(probeRtt) })}
        </span>
        <div className="wg-ops-gw-exit-ip">
          <span className="wg-muted">{lang === "ru" ? "Выход:" : "Exit:"}</span>
          <span className="wg-mono">{probeIp || "—"}</span>
        </div>
      </div>
    );
  }
  return (
    <div>
      <span className="wg-ops-pill wg-ops-pill-danger">
        <span className="wg-ops-pill-dot" aria-hidden="true" />
        {t("gateways.probeFail")}
      </span>
      {probeErr ? (
        <div className="wg-small wg-muted" style={{ marginTop: 3 }}>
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
  onCopyEndpoint,
  onEdit,
  onDelete
}: {
  gw: GatewayDTO;
  liveProbe?: ProbeResultDTO;
  busyKey: string | null;
  onProbe: (gw: GatewayDTO) => void;
  onCopyEndpoint: (gw: GatewayDTO) => void;
  onEdit: (gw: GatewayDTO) => void;
  onDelete: (gw: GatewayDTO) => void;
}) {
  const { t, lang } = useI18n();
  const isProbing = busyKey === `probe-${gw.id}`;
  const endpoint = formatGatewayEndpoint(gw);

  const menuItems: DropdownMenuItem[] = [
    ...(endpoint !== "—"
      ? [
          {
            id: "copy-endpoint",
            label: lang === "ru" ? "Копировать endpoint" : "Copy endpoint",
            icon: <CopyIcon size={14} />,
            onSelect: () => onCopyEndpoint(gw)
          }
        ]
      : []),
    {
      id: "probe",
      label: t("gateways.probeButton"),
      icon: <RefreshIcon size={14} />,
      disabled: isProbing,
      onSelect: () => onProbe(gw)
    },
    {
      id: "edit",
      label: t("common.edit"),
      icon: <EditIcon size={14} />,
      onSelect: () => onEdit(gw)
    },
    {
      id: "delete",
      label: t("common.delete"),
      danger: true,
      dividerBefore: true,
      disabled: busyKey === `del-${gw.id}`,
      onSelect: () => onDelete(gw)
    }
  ];

  return (
    <tr className={isProbing ? "is-row-active" : undefined}>
      <td>
        <div className="wg-kv">
          <strong className="wg-mono">{gw.name}</strong>
          <span className="wg-ops-pill wg-ops-pill-purple wg-mono">{gw.protocol}</span>
        </div>
        <div className="wg-small wg-muted wg-tabular">
          <span className="wg-mono">#{gw.id}</span> · {formatDateTime(gw.created_at)}
        </div>
      </td>
      <td className="wg-small wg-mono">
        <div className="wg-ops-gw-endpoint">{endpoint}</div>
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
      <td className="wg-col-actions">
        <div className="wg-row-actions">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("gateways.probeButton")} (${gw.name})`}
            disabled={isProbing}
            onClick={() => onProbe(gw)}
          >
            {isProbing ? t("gateways.probingButton") : t("gateways.probeButton")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={`${t("common.edit")} (${gw.name})`}
            onClick={() => onEdit(gw)}
          >
            {t("common.edit")}
          </button>
          <DropdownMenu
            ariaLabel={`${t("common.moreActions")} (${gw.name})`}
            items={menuItems}
          />
        </div>
      </td>
    </tr>
  );
}

function GatewaysToolbar({
  nodes,
  searchQuery,
  probeNodeId,
  loading,
  probingAll,
  visibleCount,
  onSearchChange,
  onProbeNodeChange,
  onProbeAll,
  onRefresh
}: {
  nodes: NodeDTO[];
  searchQuery: string;
  probeNodeId: string;
  loading: boolean;
  probingAll: boolean;
  visibleCount: number;
  onSearchChange: (val: string) => void;
  onProbeNodeChange: (val: string) => void;
  onProbeAll: () => void;
  onRefresh: () => void;
}) {
  const { t, lang } = useI18n();
  const probeNodeOptions: SelectOption[] = [
    { value: "", label: t("gateways.probeNodeAuto") },
    ...nodes.map((n) => ({
      value: String(n.id),
      label: n.name,
      badge: n.enabled ? undefined : t("common.disabled")
    }))
  ];
  const searchPlaceholder =
    lang === "ru" ? "Поиск по имени, протоколу или хосту…" : "Search name, protocol, or host…";
  const probeViaLabel = lang === "ru" ? "Проверка через" : "Probe via";
  const probeAllLabel = lang === "ru" ? "Проверить все" : "Probe All";

  return (
    <div className="wg-ops-toolbar">
      <div className="wg-ops-toolbar-left">
        <div className="wg-ops-search-wrap">
          <span className="wg-ops-search-icon" aria-hidden="true">
            <SearchIcon size={14} />
          </span>
          <input
            type="search"
            aria-label={t("common.search")}
            className="wg-input wg-ops-search-input"
            value={searchQuery}
            placeholder={searchPlaceholder}
            onChange={(e) => onSearchChange(e.target.value)}
          />
        </div>
        <div className="wg-ops-probe-via">
          <span className="wg-ops-probe-via-label">{probeViaLabel}</span>
          <Select
            id="wg-gw-probe-node"
            ariaLabel={t("gateways.probeNodeLabel")}
            autoWidth
            value={probeNodeId}
            options={probeNodeOptions}
            onChange={onProbeNodeChange}
          />
        </div>
      </div>
      <div className="wg-ops-toolbar-right">
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading || probingAll || visibleCount === 0}
          onClick={onProbeAll}
        >
          {probingAll ? t("gateways.probingButton") : probeAllLabel}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          disabled={loading || probingAll}
          onClick={onRefresh}
        >
          <RefreshIcon size={14} />
          {t("common.refresh")}
        </button>
      </div>
    </div>
  );
}

export function GatewaysTableSection({
  gateways,
  totalCount,
  nodes,
  searchQuery,
  probeNodeId,
  probeMap,
  loading,
  probingAll,
  busyKey,
  onSearchChange,
  onProbeNodeChange,
  onProbeAll,
  onRefresh,
  onCreate,
  onProbe,
  onCopyEndpoint,
  onEdit,
  onDelete
}: {
  gateways: GatewayDTO[];
  totalCount: number;
  nodes: NodeDTO[];
  searchQuery: string;
  probeNodeId: string;
  probeMap: Record<number, ProbeResultDTO>;
  loading: boolean;
  probingAll: boolean;
  busyKey: string | null;
  onSearchChange: (val: string) => void;
  onProbeNodeChange: (val: string) => void;
  onProbeAll: () => void;
  onRefresh: () => void;
  onCreate: () => void;
  onProbe: (gw: GatewayDTO) => void;
  onCopyEndpoint: (gw: GatewayDTO) => void;
  onEdit: (gw: GatewayDTO) => void;
  onDelete: (gw: GatewayDTO) => void;
}) {
  const { t, lang } = useI18n();
  const noMatchesLabel =
    lang === "ru" ? "Шлюзы по запросу не найдены." : "No gateways match your filter.";

  return (
    <section className="wg-card wg-ops-card" aria-label={t("gateways.title")}>
      <div className="wg-ops-card-header">
        <div className="wg-ops-card-head-main">
          <div className="wg-ops-card-title-row">
            <h2 className="wg-card-title">{t("gateways.title")}</h2>
            <span className="wg-ops-count-pill">{totalCount}</span>
          </div>
          <p className="wg-card-subtitle">{t("gateways.subtitle")}</p>
        </div>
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

      <GatewaysToolbar
        nodes={nodes}
        searchQuery={searchQuery}
        probeNodeId={probeNodeId}
        loading={loading}
        probingAll={probingAll}
        visibleCount={gateways.length}
        onSearchChange={onSearchChange}
        onProbeNodeChange={onProbeNodeChange}
        onProbeAll={onProbeAll}
        onRefresh={onRefresh}
      />

      {totalCount === 0 ? (
        <div className="wg-empty">{t("gateways.noGateways")}</div>
      ) : gateways.length === 0 ? (
        <div className="wg-empty">{noMatchesLabel}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("gateways.colGateway")}</th>
                <th>{t("gateways.colEndpoint")}</th>
                <th>{t("gateways.colProbe")}</th>
                <th className="wg-col-actions-head">{t("gateways.colActions")}</th>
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
                  onCopyEndpoint={onCopyEndpoint}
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
