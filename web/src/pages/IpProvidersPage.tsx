import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  IPCheckDTO,
  IPRotationDTO,
  IPRotationPlanInput,
  IPRotationState,
  NodeDTO,
  ProviderDTO,
  ProviderKind
} from "../api/types";
import { PlusIcon, RefreshIcon, UndoIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { formatDateTime, formatRtt } from "../utils/format";

interface IpProvidersPageProps {
  api: WaygateApiClient;
  initialNodes?: NodeDTO[];
  initialChecks?: IPCheckDTO[];
  initialProviders?: ProviderDTO[];
  initialRotations?: IPRotationDTO[];
  initialPlanProviderId?: number | null;
  initialPlanDnsProviderId?: number | null;
  initialProviderModalOpen?: boolean;
  initialProviderKind?: ProviderKind;
}

export const PROVIDER_FIELDS: Record<
  ProviderKind,
  Array<{ key: string; label: string; secret?: boolean }>
> = {
  manual: [
    { key: "label", label: "Метка (label)" },
    { key: "notes", label: "Заметки (notes)" }
  ],
  hetzner: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "ip_type", label: "IP Type (primary / floating)" },
    { key: "server_id", label: "Server ID" },
    { key: "datacenter", label: "Datacenter (опционально)" },
    {
      key: "home_location",
      label: "Home Location (для floating IP без Server ID, опционально)"
    }
  ],
  cloudflare: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "zone_id", label: "Zone ID" }
  ],
  sprintbox: [
    { key: "api_token", label: "API Token", secret: true },
    { key: "server_id", label: "Server ID" },
    { key: "base_url", label: "API Base URL (опционально, HTTPS)" }
  ]
};

const WIZARD_STEPS: Array<{ key: string; label: string }> = [
  { key: "planned", label: "1. Plan" },
  { key: "gated", label: "2. Gate" },
  { key: "cutting_over", label: "3. Cutover" },
  { key: "verifying", label: "4. Verify" },
  { key: "completed", label: "5. Completed" }
];

function rotationStepRank(state: IPRotationState): number {
  switch (state) {
    case "planned":
      return 0;
    case "gated":
      return 1;
    case "cutting_over":
      return 2;
    case "verifying":
      return 3;
    case "completed":
      return 4;
    default:
      return -1;
  }
}

export function canGateRotation(state: IPRotationState): boolean {
  return state === "planned";
}

export function canCutoverRotation(state: IPRotationState): boolean {
  return state === "gated" || state === "cutting_over";
}

export function canVerifyRotation(state: IPRotationState): boolean {
  return state === "verifying";
}

export function canRollbackRotation(state: IPRotationState): boolean {
  return (
    state === "cutting_over" ||
    state === "verifying" ||
    state === "failed" ||
    state === "rolling_back"
  );
}

export function isCloudIpAllocator(kind?: ProviderKind | null): boolean {
  return kind === "hetzner" || kind === "sprintbox";
}

export interface RotationPlanFormValues {
  nodeId: number;
  providerId: string;
  providerKind?: ProviderKind | null;
  dnsProviderId: string;
  newIpv4: string;
  newIpv6: string;
  allocateIpv4: boolean;
  allocateIpv6: boolean;
  domain: string;
}

export function buildRotationPlanPayload(
  values: RotationPlanFormValues
): IPRotationPlanInput {
  const canAllocate = isCloudIpAllocator(values.providerKind);
  const allocateIpv4 = canAllocate && values.allocateIpv4;
  const allocateIpv6 = canAllocate && values.allocateIpv6;
  return {
    node_id: values.nodeId,
    provider_id: values.providerId ? Number(values.providerId) : null,
    dns_provider_id: values.dnsProviderId ? Number(values.dnsProviderId) : null,
    new_ipv4: allocateIpv4 ? undefined : values.newIpv4.trim() || undefined,
    new_ipv6: allocateIpv6 ? undefined : values.newIpv6.trim() || undefined,
    allocate_ipv4: canAllocate ? allocateIpv4 : undefined,
    allocate_ipv6: canAllocate ? allocateIpv6 : undefined,
    domain: values.domain.trim() || undefined
  };
}

function rotationBadgeClass(state: IPRotationState): string {
  switch (state) {
    case "completed":
      return "wg-badge-ok";
    case "rolled_back":
    case "rolling_back":
      return "wg-badge-warn";
    case "failed":
      return "wg-badge-danger";
    default:
      return "wg-badge-info";
  }
}

export const IP_CHECKS_HISTORY_LIMIT = 100;
export const IP_CHECKS_LATEST_GLOBAL_LIMIT = 500;

export function parseFilterNodeId(filter: string): number | undefined {
  if (!filter || filter === "all") {
    return undefined;
  }
  const parsed = Number(filter);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined;
}

export function buildLatestByNodeFamily(checks: IPCheckDTO[]): Map<string, IPCheckDTO> {
  const map = new Map<string, IPCheckDTO>();
  for (const chk of checks) {
    const key = `${chk.node_id}:${chk.family}`;
    const existing = map.get(key);
    if (!existing) {
      map.set(key, chk);
      continue;
    }
    const chkTs = Date.parse(chk.checked_at);
    const existingTs = Date.parse(existing.checked_at);
    const isNewer =
      Number.isFinite(chkTs) && Number.isFinite(existingTs) && chkTs !== existingTs
        ? chkTs > existingTs
        : chk.id > existing.id;
    if (isNewer) {
      map.set(key, chk);
    }
  }
  return map;
}

export async function fetchIpChecksHistory(
  api: WaygateApiClient,
  filterNodeId?: number
): Promise<IPCheckDTO[]> {
  const res = await api.listIpChecks(
    filterNodeId !== undefined
      ? { node_id: filterNodeId, limit: IP_CHECKS_HISTORY_LIMIT }
      : { limit: IP_CHECKS_HISTORY_LIMIT }
  );
  return res.items;
}

export async function fetchLatestIpChecksForNodes(
  api: WaygateApiClient,
  nodes: NodeDTO[],
  seedChecks: IPCheckDTO[] = [],
  seedIsUnfiltered = false
): Promise<IPCheckDTO[]> {
  const combined = [...seedChecks];
  let latestMap = buildLatestByNodeFamily(combined);

  const hasMissingConfiguredFamily = (node: NodeDTO): boolean => {
    if (node.public_ipv4 && !latestMap.has(`${node.id}:ipv4`)) {
      return true;
    }
    if (node.public_ipv6 && !latestMap.has(`${node.id}:ipv6`)) {
      return true;
    }
    if (!node.public_ipv4 && !node.public_ipv6) {
      return !latestMap.has(`${node.id}:ipv4`) && !latestMap.has(`${node.id}:ipv6`);
    }
    return false;
  };

  let missingNodes = nodes.filter(hasMissingConfiguredFamily);
  if (missingNodes.length === 0) {
    return Array.from(latestMap.values());
  }

  // If the seed was already an unfiltered global query that returned fewer rows than its cap,
  // no older rows exist in storage, so skip redundant follow-up queries.
  if (seedIsUnfiltered && seedChecks.length < IP_CHECKS_HISTORY_LIMIT) {
    return Array.from(latestMap.values());
  }

  let globalReturnedCount = 0;
  const globalRes = await api.listIpChecks({ limit: IP_CHECKS_LATEST_GLOBAL_LIMIT });
  globalReturnedCount = globalRes.items.length;
  combined.push(...globalRes.items);
  latestMap = buildLatestByNodeFamily(combined);
  missingNodes = nodes.filter(hasMissingConfiguredFamily);

  // If the global cap was reached and some nodes are still missing latest checks
  // (e.g. pushed past row 500 by high-volume checks on other nodes), query per node.
  if (missingNodes.length > 0 && globalReturnedCount >= IP_CHECKS_LATEST_GLOBAL_LIMIT) {
    const perNodeResults = await Promise.all(
      missingNodes.map((node) =>
        api.listIpChecks({ node_id: node.id, limit: IP_CHECKS_HISTORY_LIMIT })
      )
    );
    for (const res of perNodeResults) {
      combined.push(...res.items);
    }
    latestMap = buildLatestByNodeFamily(combined);
  }

  return Array.from(latestMap.values());
}

export function IpProvidersPage({
  api,
  initialNodes,
  initialChecks,
  initialProviders,
  initialRotations,
  initialPlanProviderId = null,
  initialPlanDnsProviderId = null,
  initialProviderModalOpen = false,
  initialProviderKind = "manual"
}: IpProvidersPageProps) {
  const [nodes, setNodes] = useState<NodeDTO[]>(initialNodes ?? []);
  const [checks, setChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [latestChecks, setLatestChecks] = useState<IPCheckDTO[]>(initialChecks ?? []);
  const [providers, setProviders] = useState<ProviderDTO[]>(initialProviders ?? []);
  const [rotations, setRotations] = useState<IPRotationDTO[]>(initialRotations ?? []);
  const [activeRotationId, setActiveRotationId] = useState<number | null>(
    initialRotations?.[0]?.id ?? null
  );

  const [checkNodeFilter, setCheckNodeFilter] = useState<string>("all");
  const checkNodeFilterRef = useRef<string>("all");
  const historyRequestIdRef = useRef(0);
  const [loading, setLoading] = useState(false);
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  // Provider creation modal
  const [providerModalOpen, setProviderModalOpen] = useState(initialProviderModalOpen);
  const [providerName, setProviderName] = useState("");
  const [providerKind, setProviderKind] = useState<ProviderKind>(initialProviderKind);
  const [providerConfig, setProviderConfig] = useState<Record<string, string>>({});

  // Rotation plan form
  const [planNodeId, setPlanNodeId] = useState<string>(
    initialNodes?.[0] ? String(initialNodes[0].id) : ""
  );
  const [planProviderId, setPlanProviderId] = useState<string>(
    initialPlanProviderId !== null ? String(initialPlanProviderId) : ""
  );
  const [planDnsProviderId, setPlanDnsProviderId] = useState<string>(
    initialPlanDnsProviderId !== null ? String(initialPlanDnsProviderId) : ""
  );
  const [planNewIpv4, setPlanNewIpv4] = useState("");
  const [planNewIpv6, setPlanNewIpv6] = useState("");
  const [planAllocateIpv4, setPlanAllocateIpv4] = useState(false);
  const [planAllocateIpv6, setPlanAllocateIpv6] = useState(false);
  const [planDomain, setPlanDomain] = useState("");

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    const requestId = ++historyRequestIdRef.current;
    const filterNodeId = parseFilterNodeId(checkNodeFilterRef.current);
    try {
      const [nodesRes, historyItems, providersRes, rotationsRes] = await Promise.all([
        api.listNodes(),
        fetchIpChecksHistory(api, filterNodeId),
        api.listProviders(),
        api.listIpRotations()
      ]);
      const latestItems = await fetchLatestIpChecksForNodes(
        api,
        nodesRes.items,
        historyItems,
        filterNodeId === undefined
      );
      setNodes(nodesRes.items);
      if (historyRequestIdRef.current === requestId) {
        setChecks(historyItems);
      }
      setLatestChecks(latestItems);
      setProviders(providersRes.items);
      setRotations(rotationsRes.items);
      setPlanNodeId((prev) => prev || (nodesRes.items[0] ? String(nodesRes.items[0].id) : ""));
      setActiveRotationId((prev) => {
        if (prev !== null && rotationsRes.items.some((r) => r.id === prev)) {
          return prev;
        }
        return rotationsRes.items[0]?.id ?? null;
      });
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Не удалось загрузить состояние IP и провайдеров"
      );
    } finally {
      setLoading(false);
    }
  }, [api]);

  const handleCheckNodeFilterChange = useCallback(
    async (nextFilter: string) => {
      checkNodeFilterRef.current = nextFilter;
      setCheckNodeFilter(nextFilter);
      const requestId = ++historyRequestIdRef.current;
      const filterNodeId = parseFilterNodeId(nextFilter);
      setError(null);
      try {
        const items = await fetchIpChecksHistory(api, filterNodeId);
        if (historyRequestIdRef.current === requestId) {
          setChecks(items);
          setLatestChecks((prev) =>
            Array.from(buildLatestByNodeFamily([...prev, ...items]).values())
          );
        }
      } catch (err) {
        if (historyRequestIdRef.current === requestId) {
          setError(
            err instanceof Error ? err.message : "Не удалось загрузить историю проверок IP"
          );
        }
      }
    },
    [api]
  );

  useEffect(() => {
    if (!initialNodes && !initialChecks && !initialProviders && !initialRotations) {
      void loadAll();
    }
  }, [initialChecks, initialNodes, initialProviders, initialRotations, loadAll]);

  const latestByNodeFamily = useMemo(
    () => buildLatestByNodeFamily(latestChecks),
    [latestChecks]
  );

  const filteredChecks = useMemo(() => {
    if (checkNodeFilter === "all") {
      return checks;
    }
    return checks.filter((chk) => String(chk.node_id) === checkNodeFilter);
  }, [checkNodeFilter, checks]);

  const activeRotation = useMemo(
    () => rotations.find((r) => r.id === activeRotationId) ?? null,
    [activeRotationId, rotations]
  );

  const ipProviders = useMemo(
    () => providers.filter((p) => p.kind !== "cloudflare"),
    [providers]
  );

  const dnsProviders = useMemo(
    () => providers.filter((p) => p.kind === "cloudflare"),
    [providers]
  );

  const selectedIpProvider = useMemo(
    () => ipProviders.find((p) => String(p.id) === planProviderId) ?? null,
    [ipProviders, planProviderId]
  );

  const canAllocateCloudIp = isCloudIpAllocator(selectedIpProvider?.kind);

  async function handleRunChecks(nodeId?: number) {
    setBusyKey(nodeId ? `check-${nodeId}` : "check-all");
    setError(null);
    try {
      const res = await api.runIpChecks(nodeId);
      setNotice(`Выполнено проверок IP: ${res.items.length}.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось запустить проверку IP");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleCreateProvider(event: FormEvent) {
    event.preventDefault();
    setBusyKey("create-provider");
    setError(null);
    const cleanedConfig: Record<string, string> = {};
    for (const [k, v] of Object.entries(providerConfig)) {
      if (v.trim()) {
        cleanedConfig[k] = v.trim();
      }
    }
    try {
      const created = await api.createProvider({
        name: providerName.trim(),
        kind: providerKind,
        config: cleanedConfig
      });
      setProviderName("");
      setProviderConfig({});
      setProviderModalOpen(false);
      setNotice(`Провайдер «${created.name}» (${created.kind}) добавлен.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка добавления провайдера");
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDeleteProvider(provider: ProviderDTO) {
    setBusyKey(`del-prov-${provider.id}`);
    setError(null);
    try {
      await api.deleteProvider(provider.id);
      if (planProviderId === String(provider.id)) {
        setPlanProviderId("");
        setPlanAllocateIpv4(false);
        setPlanAllocateIpv6(false);
      }
      if (planDnsProviderId === String(provider.id)) {
        setPlanDnsProviderId("");
      }
      setNotice(`Провайдер «${provider.name}» удалён.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить провайдер");
    } finally {
      setBusyKey(null);
    }
  }

  async function handlePlanRotation(event: FormEvent) {
    event.preventDefault();
    const nodeId = Number(planNodeId);
    if (!Number.isInteger(nodeId) || nodeId <= 0) {
      setError("Выберите целевой узел для ротации IP.");
      return;
    }
    setBusyKey("rot-plan");
    setError(null);
    try {
      const created = await api.planIpRotation(
        buildRotationPlanPayload({
          nodeId,
          providerId: planProviderId,
          providerKind: selectedIpProvider?.kind ?? null,
          dnsProviderId: planDnsProviderId,
          newIpv4: planNewIpv4,
          newIpv6: planNewIpv6,
          allocateIpv4: planAllocateIpv4,
          allocateIpv6: planAllocateIpv6,
          domain: planDomain
        })
      );
      setRotations((prev) => [created, ...prev.filter((r) => r.id !== created.id)]);
      setActiveRotationId(created.id);
      setPlanNewIpv4("");
      setPlanNewIpv6("");
      setPlanAllocateIpv4(false);
      setPlanAllocateIpv6(false);
      setPlanDomain("");
      setNotice(`План замены IP #${created.id} создан (${created.state}).`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось создать план ротации");
    } finally {
      setBusyKey(null);
    }
  }

  async function runRotationAction(
    rot: IPRotationDTO,
    action: "gate" | "cutover" | "verify" | "rollback"
  ) {
    setBusyKey(`rot-${action}-${rot.id}`);
    setError(null);
    try {
      let updated: IPRotationDTO;
      if (action === "gate") {
        updated = await api.gateIpRotation(rot.id);
      } else if (action === "cutover") {
        updated = await api.cutoverIpRotation(rot.id);
      } else if (action === "verify") {
        updated = await api.verifyIpRotation(rot.id);
      } else {
        updated = await api.rollbackIpRotation(rot.id);
      }
      setRotations((prev) =>
        prev.map((item) => (item.id === updated.id ? updated : item))
      );
      setActiveRotationId(updated.id);
      setNotice(`Ротация #${updated.id}: шаг ${action} -> состояние ${updated.state}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : `Ошибка шага ${action}`);
    } finally {
      setBusyKey(null);
    }
  }

  return (
    <>
      {error ? (
        <div className="wg-banner wg-banner-error" role="alert">
          <span>{error}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setError(null)}>
            Скрыть
          </button>
        </div>
      ) : null}

      {notice ? (
        <div className="wg-banner wg-banner-ok" role="status">
          <span>{notice}</span>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => setNotice(null)}>
            OK
          </button>
        </div>
      ) : null}

      {/* Current IPv4/IPv6 health per node */}
      <section className="wg-card" aria-label="Здоровье IP-адресов">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Здоровье IPv4 / IPv6 по узлам</h2>
            <p className="wg-card-subtitle">
              Актуальный статус доступности входных и выходных адресов
            </p>
          </div>
          <div className="wg-btn-group">
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              disabled={busyKey === "check-all"}
              onClick={() => void handleRunChecks()}
            >
              {busyKey === "check-all" ? "Проверка…" : "Проверить сейчас"}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={loading}
              onClick={() => void loadAll()}
            >
              <RefreshIcon size={14} />
              Обновить
            </button>
          </div>
        </div>

        {nodes.length === 0 ? (
          <div className="wg-empty">Узлы отсутствуют.</div>
        ) : (
          <div className="wg-grid-3" style={{ marginBottom: 14 }}>
            {nodes.map((node) => {
              const v4 = latestByNodeFamily.get(`${node.id}:ipv4`);
              const v6 = latestByNodeFamily.get(`${node.id}:ipv6`);
              return (
                <article key={node.id} className="wg-card" style={{ padding: 14 }}>
                  <div className="wg-card-header" style={{ marginBottom: 8 }}>
                    <strong>
                      {node.name} ({node.role})
                    </strong>
                    <button
                      type="button"
                      className="wg-btn wg-btn-sm"
                      disabled={busyKey === `check-${node.id}`}
                      onClick={() => void handleRunChecks(node.id)}
                    >
                      Проверить
                    </button>
                  </div>
                  <div className="wg-form" style={{ gap: 8 }}>
                    <div className="wg-kv">
                      <span className="wg-small wg-mono">
                        IPv4: {node.public_ipv4 || "—"}
                      </span>
                      {v4 ? (
                        <span
                          className={`wg-badge ${v4.ok ? "wg-badge-ok" : "wg-badge-danger"}`}
                        >
                          {v4.ok ? `OK ${formatRtt(v4.rtt_ms)}` : `FAIL (${v4.detail})`}
                        </span>
                      ) : (
                        <span className="wg-badge">нет данных</span>
                      )}
                    </div>
                    <div className="wg-kv">
                      <span className="wg-small wg-mono">
                        IPv6: {node.public_ipv6 || "—"}
                      </span>
                      {v6 ? (
                        <span
                          className={`wg-badge ${v6.ok ? "wg-badge-ok" : "wg-badge-danger"}`}
                        >
                          {v6.ok ? `OK ${formatRtt(v6.rtt_ms)}` : `FAIL (${v6.detail})`}
                        </span>
                      ) : (
                        <span className="wg-badge">нет данных</span>
                      )}
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        )}

        <div className="wg-card-header" style={{ marginBottom: 8 }}>
          <h3 className="wg-card-title">История проверок (`ip_checks`)</h3>
          <select
            aria-label="Фильтр узла для проверок IP"
            className="wg-select"
            style={{ width: "auto" }}
            value={checkNodeFilter}
            onChange={(e) => void handleCheckNodeFilterChange(e.target.value)}
          >
            <option value="all">Все узлы</option>
            {nodes.map((n) => (
              <option key={n.id} value={String(n.id)}>
                {n.name}
              </option>
            ))}
          </select>
        </div>
        {filteredChecks.length === 0 ? (
          <div className="wg-empty">История проверок пуста.</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>Узел</th>
                  <th>IP / Семейство</th>
                  <th>Порт</th>
                  <th>Результат</th>
                  <th>RTT</th>
                  <th>Время</th>
                </tr>
              </thead>
              <tbody>
                {filteredChecks.slice(0, IP_CHECKS_HISTORY_LIMIT).map((chk) => (
                  <tr key={chk.id}>
                    <td>{chk.node_name || `#${chk.node_id}`}</td>
                    <td className="wg-mono wg-small">
                      {chk.ip} ({chk.family})
                    </td>
                    <td className="wg-mono">{chk.port}</td>
                    <td>
                      <span
                        className={`wg-badge ${chk.ok ? "wg-badge-ok" : "wg-badge-danger"}`}
                      >
                        {chk.ok ? "OK" : "FAIL"}
                      </span>{" "}
                      {chk.detail ? (
                        <span className="wg-small wg-muted">{chk.detail}</span>
                      ) : null}
                    </td>
                    <td className="wg-mono">{formatRtt(chk.rtt_ms)}</td>
                    <td className="wg-small wg-muted">{formatDateTime(chk.checked_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Step-by-step IP Rotation Wizard */}
      <section className="wg-card" aria-label="Мастер замены IP">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Пошаговый мастер замены IP</h2>
            <p className="wg-card-subtitle">
              Plan → Gate pre-check → Cutover → Verify → Completed (с откатом на каждом шаге)
            </p>
          </div>
        </div>

        <form className="wg-form" onSubmit={handlePlanRotation} style={{ marginBottom: 16 }}>
          <div className="wg-grid-4">
            <div className="wg-field">
              <label htmlFor="wg-rot-node">Узел</label>
              <select
                id="wg-rot-node"
                className="wg-select"
                value={planNodeId}
                onChange={(e) => setPlanNodeId(e.target.value)}
                required
              >
                <option value="">Выберите узел</option>
                {nodes.map((n) => (
                  <option key={n.id} value={String(n.id)}>
                    {n.name} ({n.role})
                  </option>
                ))}
              </select>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rot-prov">IP-провайдер (опционально)</label>
              <select
                id="wg-rot-prov"
                className="wg-select"
                value={planProviderId}
                onChange={(e) => {
                  const nextId = e.target.value;
                  setPlanProviderId(nextId);
                  const nextProv = ipProviders.find((p) => String(p.id) === nextId);
                  if (!isCloudIpAllocator(nextProv?.kind)) {
                    setPlanAllocateIpv4(false);
                    setPlanAllocateIpv6(false);
                  }
                }}
              >
                <option value="">manual (без провайдера)</option>
                {ipProviders.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({p.kind})
                  </option>
                ))}
              </select>
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rot-ipv4">Новый IPv4</label>
              <input
                id="wg-rot-ipv4"
                className="wg-input wg-mono"
                value={planNewIpv4}
                disabled={canAllocateCloudIp && planAllocateIpv4}
                onChange={(e) => setPlanNewIpv4(e.target.value)}
                placeholder="203.0.113.25"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-rot-ipv6">Новый IPv6</label>
              <input
                id="wg-rot-ipv6"
                className="wg-input wg-mono"
                value={planNewIpv6}
                disabled={canAllocateCloudIp && planAllocateIpv6}
                onChange={(e) => setPlanNewIpv6(e.target.value)}
                placeholder="2001:db8::25"
              />
            </div>
          </div>
          {canAllocateCloudIp ? (
            <div className="wg-btn-group">
              <label className="wg-checkbox">
                <input
                  id="wg-rot-alloc-v4"
                  type="checkbox"
                  checked={planAllocateIpv4}
                  onChange={(e) => {
                    const checked = e.target.checked;
                    setPlanAllocateIpv4(checked);
                    if (checked) {
                      setPlanNewIpv4("");
                    }
                  }}
                />
                Выделить новый IPv4 через облако (<code>allocate_ipv4</code>)
              </label>
              <label className="wg-checkbox">
                <input
                  id="wg-rot-alloc-v6"
                  type="checkbox"
                  checked={planAllocateIpv6}
                  onChange={(e) => {
                    const checked = e.target.checked;
                    setPlanAllocateIpv6(checked);
                    if (checked) {
                      setPlanNewIpv6("");
                    }
                  }}
                />
                Выделить новый IPv6 через облако (<code>allocate_ipv6</code>)
              </label>
            </div>
          ) : null}
          <div className="wg-filters">
            <select
              id="wg-rot-dns-prov"
              aria-label="DNS-провайдер Cloudflare"
              className="wg-select"
              value={planDnsProviderId}
              onChange={(e) => setPlanDnsProviderId(e.target.value)}
            >
              <option value="">DNS-провайдер: не выбран</option>
              {dnsProviders.map((p) => (
                <option key={p.id} value={String(p.id)}>
                  {p.name} ({p.kind})
                </option>
              ))}
            </select>
            <input
              aria-label="Домен для DNS-обновления"
              className="wg-input wg-mono"
              value={planDomain}
              onChange={(e) => setPlanDomain(e.target.value)}
              placeholder="DNS домен (напр. relay.example.com)"
            />
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={busyKey === "rot-plan"}
            >
              {busyKey === "rot-plan" ? "Создание плана…" : "Создать план (Plan)"}
            </button>
          </div>
        </form>

        {activeRotation ? (
          <div className="wg-card" style={{ marginBottom: 14 }}>
            <div className="wg-card-header">
              <div className="wg-kv">
                <strong>
                  Ротация #{activeRotation.id} — {activeRotation.node_name}
                </strong>
                <span className={`wg-badge ${rotationBadgeClass(activeRotation.state)}`}>
                  {activeRotation.state}
                </span>
              </div>
              <div className="wg-btn-group">
                {canGateRotation(activeRotation.state) ? (
                  <button
                    type="button"
                    data-rotation-action="gate"
                    className="wg-btn wg-btn-primary wg-btn-sm"
                    disabled={busyKey === `rot-gate-${activeRotation.id}`}
                    onClick={() => void runRotationAction(activeRotation, "gate")}
                  >
                    Gate pre-check
                  </button>
                ) : null}
                {canCutoverRotation(activeRotation.state) ? (
                  <button
                    type="button"
                    data-rotation-action="cutover"
                    className="wg-btn wg-btn-primary wg-btn-sm"
                    disabled={busyKey === `rot-cutover-${activeRotation.id}`}
                    onClick={() => void runRotationAction(activeRotation, "cutover")}
                  >
                    {activeRotation.state === "cutting_over"
                      ? "Возобновить Cutover"
                      : "Cutover"}
                  </button>
                ) : null}
                {canVerifyRotation(activeRotation.state) ? (
                  <button
                    type="button"
                    data-rotation-action="verify"
                    className="wg-btn wg-btn-primary wg-btn-sm"
                    disabled={busyKey === `rot-verify-${activeRotation.id}`}
                    onClick={() => void runRotationAction(activeRotation, "verify")}
                  >
                    Verify
                  </button>
                ) : null}
                {canRollbackRotation(activeRotation.state) ? (
                  <button
                    type="button"
                    data-rotation-action="rollback"
                    className="wg-btn wg-btn-danger wg-btn-sm"
                    disabled={busyKey === `rot-rollback-${activeRotation.id}`}
                    onClick={() => void runRotationAction(activeRotation, "rollback")}
                  >
                    <UndoIcon size={14} />
                    {activeRotation.state === "rolling_back"
                      ? "Возобновить откат (Rollback)"
                      : "Откатить (Rollback)"}
                  </button>
                ) : null}
              </div>
            </div>

            <div className="wg-stepper" aria-label="Этапы ротации">
              {WIZARD_STEPS.map((step, idx) => {
                const rank = rotationStepRank(activeRotation.state);
                let cls = "";
                if (activeRotation.state === "failed") {
                  cls = idx === 0 ? "is-failed" : "";
                } else if (rank > idx || activeRotation.state === "completed") {
                  cls = "is-done";
                } else if (rank === idx) {
                  cls = "is-current";
                }
                return (
                  <span key={step.key} className={`wg-step ${cls}`}>
                    {step.label}
                  </span>
                );
              })}
              {activeRotation.state === "failed" ? (
                <span className="wg-step is-failed">Failed</span>
              ) : null}
              {activeRotation.state === "rolling_back" ? (
                <span className="wg-step is-current">Rolling Back</span>
              ) : null}
              {activeRotation.state === "rolled_back" ? (
                <span className="wg-step is-done">Rolled Back</span>
              ) : null}
            </div>

            <div className="wg-small wg-mono" style={{ marginBottom: 10 }}>
              IPv4: {activeRotation.old_ipv4 || "—"} → {activeRotation.new_ipv4 || "—"} ·
              IPv6: {activeRotation.old_ipv6 || "—"} → {activeRotation.new_ipv6 || "—"}
            </div>

            {activeRotation.error ? (
              <div className="wg-banner wg-banner-error" style={{ marginBottom: 10 }}>
                {activeRotation.error}
              </div>
            ) : null}

            <div className="wg-grid-2">
              <div>
                <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
                  План замены (`plan`)
                </div>
                <pre>{JSON.stringify(activeRotation.plan ?? {}, null, 2)}</pre>
              </div>
              <div>
                <div className="wg-small wg-muted" style={{ marginBottom: 4 }}>
                  План отката (`rollback`)
                </div>
                <pre>{JSON.stringify(activeRotation.rollback ?? {}, null, 2)}</pre>
              </div>
            </div>
          </div>
        ) : null}

        {rotations.length > 0 ? (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Узел</th>
                  <th>Статус</th>
                  <th>IPv4</th>
                  <th>Обновлено</th>
                  <th>Действие</th>
                </tr>
              </thead>
              <tbody>
                {rotations.map((rot) => (
                  <tr key={rot.id}>
                    <td className="wg-mono">#{rot.id}</td>
                    <td>{rot.node_name || `#${rot.node_id}`}</td>
                    <td>
                      <span className={`wg-badge ${rotationBadgeClass(rot.state)}`}>
                        {rot.state}
                      </span>
                    </td>
                    <td className="wg-mono wg-small">
                      {rot.old_ipv4 || "—"} → {rot.new_ipv4 || "—"}
                    </td>
                    <td className="wg-small wg-muted">{formatDateTime(rot.updated_at)}</td>
                    <td>
                      <button
                        type="button"
                        className="wg-btn wg-btn-sm"
                        onClick={() => setActiveRotationId(rot.id)}
                      >
                        Открыть
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="wg-empty">Операции замены IP ещё не запускались.</div>
        )}
      </section>

      {/* Cloud / DNS Providers */}
      <section className="wg-card" aria-label="Провайдеры облака и DNS">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Провайдеры облака и DNS</h2>
            <p className="wg-card-subtitle">
              Секретные токены шифруются на сервере и никогда не возвращаются в UI — отображаются только имена ключей (`configured_keys`)
            </p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={() => {
              setProviderName("");
              setProviderKind("manual");
              setProviderConfig({});
              setProviderModalOpen(true);
            }}
          >
            <PlusIcon size={14} />
            Добавить провайдер
          </button>
        </div>

        {providers.length === 0 ? (
          <div className="wg-empty">Провайдеры не настроены.</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>Название</th>
                  <th>Тип</th>
                  <th>Настроенные ключи</th>
                  <th>Создан</th>
                  <th>Действия</th>
                </tr>
              </thead>
              <tbody>
                {providers.map((prov) => (
                  <tr key={prov.id}>
                    <td>
                      <strong>{prov.name}</strong>
                    </td>
                    <td>
                      <span className="wg-badge wg-badge-info">{prov.kind}</span>
                    </td>
                    <td>
                      <div className="wg-kv">
                        {prov.configured_keys.length === 0 ? (
                          <span className="wg-muted wg-small">—</span>
                        ) : (
                          prov.configured_keys.map((k) => (
                            <span key={k} className="wg-badge wg-mono">
                              {k}
                            </span>
                          ))
                        )}
                      </div>
                    </td>
                    <td className="wg-small wg-muted">{formatDateTime(prov.created_at)}</td>
                    <td>
                      <button
                        type="button"
                        className="wg-btn wg-btn-danger wg-btn-sm"
                        disabled={busyKey === `del-prov-${prov.id}`}
                        onClick={() => void handleDeleteProvider(prov)}
                      >
                        Удалить
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Modal
        open={providerModalOpen}
        title="Добавить облачный или DNS провайдер"
        onClose={() => {
          setProviderConfig({});
          setProviderModalOpen(false);
        }}
      >
        <form className="wg-form" onSubmit={handleCreateProvider}>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-prov-name">Название</label>
              <input
                id="wg-prov-name"
                className="wg-input"
                required
                value={providerName}
                onChange={(e) => setProviderName(e.target.value)}
                placeholder="cloudflare-main"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-prov-kind">Тип провайдера</label>
              <select
                id="wg-prov-kind"
                className="wg-select"
                value={providerKind}
                onChange={(e) => {
                  setProviderKind(e.target.value as ProviderKind);
                  setProviderConfig({});
                }}
              >
                <option value="manual">manual</option>
                <option value="hetzner">hetzner</option>
                <option value="cloudflare">cloudflare</option>
                <option value="sprintbox">sprintbox</option>
              </select>
            </div>
          </div>

          {PROVIDER_FIELDS[providerKind].map((field) => (
            <div key={field.key} className="wg-field">
              <label htmlFor={`wg-prov-key-${field.key}`}>{field.label}</label>
              <input
                id={`wg-prov-key-${field.key}`}
                className="wg-input wg-mono"
                type={field.secret ? "password" : "text"}
                value={providerConfig[field.key] ?? ""}
                onChange={(e) =>
                  setProviderConfig((prev) => ({
                    ...prev,
                    [field.key]: e.target.value
                  }))
                }
              />
            </div>
          ))}

          <div className="wg-modal-footer">
            <button
              type="button"
              className="wg-btn"
              onClick={() => {
                setProviderConfig({});
                setProviderModalOpen(false);
              }}
            >
              Отмена
            </button>
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={busyKey === "create-provider"}
            >
              {busyKey === "create-provider" ? "Сохранение…" : "Сохранить провайдер"}
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
