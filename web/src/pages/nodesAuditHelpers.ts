import type { WaygateApiClient } from "../api/client";
import type {
  ClientTransport,
  NodeCreateInput,
  NodeDTO,
  NodeRole,
  RealityKeypairDTO,
  RealityMode
} from "../api/types";
import { translate, type TranslateFn } from "../i18n";

export interface NodeFormState {
  id: number | null;
  name: string;
  role: NodeRole;
  agent_addr: string;
  public_ipv4: string;
  public_ipv6: string;
  public_domain: string;
  reality_mode: RealityMode;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  exit_sni_mux: boolean;
  direct_port: string;
  transit_port: string;
  relay_slot_ports: string;
  reality_private_key: string;
  reality_public_key: string;
  reality_short_id: string;
  host_label_base: string;
  client_transport: ClientTransport;
  target_exit_node_id: string;
  enabled: boolean;
}

export function emptyNodeForm(): NodeFormState {
  return {
    id: null,
    name: "",
    role: "relay",
    agent_addr: "10.250.0.2:9223",
    public_ipv4: "",
    public_ipv6: "",
    public_domain: "",
    reality_mode: "self_steal",
    reality_sni: "",
    reality_dest: "",
    cover_tls_port: "9443",
    exit_sni_mux: true,
    direct_port: "8443",
    transit_port: "8444",
    relay_slot_ports: "{}",
    reality_private_key: "",
    reality_public_key: "",
    reality_short_id: "",
    host_label_base: "",
    client_transport: "xhttp",
    target_exit_node_id: "",
    enabled: true
  };
}

export function nodeToFormState(node: NodeDTO): NodeFormState {
  return {
    id: node.id,
    name: node.name,
    role: node.role,
    agent_addr: node.agent_addr,
    public_ipv4: node.public_ipv4,
    public_ipv6: node.public_ipv6,
    public_domain: node.public_domain ?? "",
    reality_mode: node.reality_mode,
    reality_sni: node.reality_sni,
    reality_dest: node.reality_dest,
    cover_tls_port: String(node.cover_tls_port),
    exit_sni_mux: node.exit_sni_mux,
    direct_port: String(node.direct_port),
    transit_port: String(node.transit_port),
    relay_slot_ports: JSON.stringify(node.relay_slot_ports ?? {}),
    reality_private_key: "",
    reality_public_key: node.reality_public_key,
    reality_short_id: node.reality_short_id,
    host_label_base: node.host_label_base,
    client_transport: node.client_transport ?? "xhttp",
    target_exit_node_id:
      node.role === "relay" && node.target_exit_node_id != null
        ? String(node.target_exit_node_id)
        : "",
    enabled: node.enabled
  };
}

export function applyRealityKeypairToForm(
  form: NodeFormState,
  pair: RealityKeypairDTO
): NodeFormState {
  return {
    ...form,
    reality_private_key: pair.private_key,
    reality_public_key: pair.public_key,
    reality_short_id: pair.short_id
  };
}

export async function generateAndApplyRealityKeypair(
  api: WaygateApiClient,
  form: NodeFormState
): Promise<NodeFormState> {
  const pair = await api.generateRealityKeypair();
  return applyRealityKeypairToForm(form, pair);
}

export function triggerBlobDownload(blob: Blob, filename: string): void {
  if (
    typeof document === "undefined" ||
    typeof URL === "undefined" ||
    typeof URL.createObjectURL !== "function"
  ) {
    return;
  }
  const objectUrl = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = objectUrl;
  link.download = filename;
  link.rel = "noopener";
  link.style.display = "none";
  let appended = false;
  try {
    document.body.appendChild(link);
    appended = true;
    link.click();
  } finally {
    if (appended && link.parentNode) {
      link.parentNode.removeChild(link);
    }
    if (typeof URL.revokeObjectURL === "function") {
      URL.revokeObjectURL(objectUrl);
    }
  }
}

export async function downloadAndSaveBackup(
  api: WaygateApiClient,
  downloader: (blob: Blob, filename: string) => void = triggerBlobDownload
): Promise<string> {
  const { blob, filename } = await api.downloadSystemBackup();
  downloader(blob, filename);
  return filename;
}

export async function sendTelegramTestNotification(api: WaygateApiClient): Promise<number> {
  const res = await api.sendTestNotification();
  return res.sent_to;
}

function fallbackTranslate(): TranslateFn {
  return (key, vars) => translate("en", key, vars);
}

export function parseRelaySlotPortsInput(
  rawText: string,
  t: TranslateFn = fallbackTranslate()
): {
  ports?: Record<string, number>;
  error: string | null;
} {
  if (!rawText.trim()) {
    return { ports: undefined, error: null };
  }
  try {
    const raw: unknown = JSON.parse(rawText);
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) {
      throw new Error(t("nodes.slotPortsJsonError"));
    }
    const parsed: Record<string, number> = {};
    for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
      const num = Number(v);
      if (!Number.isInteger(num) || num <= 0 || num > 65535) {
        throw new Error(t("nodes.slotPortRangeError", { slot: k }));
      }
      parsed[k] = num;
    }
    return { ports: parsed, error: null };
  } catch (err) {
    return {
      ports: undefined,
      error: err instanceof Error ? err.message : t("nodes.slotPortsJsonError")
    };
  }
}

export function buildNodePayload(
  nodeForm: NodeFormState,
  parsedRelayPorts?: Record<string, number>,
  previousNode?: Pick<NodeDTO, "role" | "target_exit_node_id"> | null
): NodeCreateInput {
  const isPatch = nodeForm.id !== null;
  const optStr = (val: string): string | undefined => {
    const trimmed = val.trim();
    return isPatch ? trimmed : trimmed || undefined;
  };

  const payload: NodeCreateInput = {
    name: nodeForm.name.trim(),
    role: nodeForm.role,
    agent_addr: nodeForm.agent_addr.trim(),
    public_ipv4: optStr(nodeForm.public_ipv4),
    public_ipv6: optStr(nodeForm.public_ipv6),
    public_domain: optStr(nodeForm.public_domain),
    reality_mode: nodeForm.reality_mode,
    reality_sni: nodeForm.reality_sni.trim(),
    reality_dest:
      nodeForm.reality_mode === "external"
        ? optStr(nodeForm.reality_dest)
        : isPatch
          ? ""
          : undefined,
    cover_tls_port: Number(nodeForm.cover_tls_port) || undefined,
    exit_sni_mux: nodeForm.exit_sni_mux,
    direct_port: Number(nodeForm.direct_port) || undefined,
    transit_port: Number(nodeForm.transit_port) || undefined,
    relay_slot_ports: parsedRelayPorts,
    reality_public_key: optStr(nodeForm.reality_public_key),
    reality_short_id: optStr(nodeForm.reality_short_id),
    host_label_base: optStr(nodeForm.host_label_base),
    client_transport: nodeForm.client_transport,
    enabled: nodeForm.enabled
  };
  if (nodeForm.role === "relay") {
    const trimmedExitId = nodeForm.target_exit_node_id.trim();
    const parsedExitId = trimmedExitId ? Number(trimmedExitId) : Number.NaN;
    payload.target_exit_node_id =
      Number.isInteger(parsedExitId) && parsedExitId > 0 ? parsedExitId : null;
  } else if (
    isPatch &&
    (previousNode?.role === "relay" || (previousNode?.target_exit_node_id ?? null) !== null)
  ) {
    payload.target_exit_node_id = null;
  }
  if (nodeForm.reality_private_key.trim()) {
    payload.reality_private_key = nodeForm.reality_private_key.trim();
  }
  return payload;
}

export interface NodeModalControllerBindings {
  sessionRef: { current: number };
  setModalOpen: (open: boolean) => void;
  setEditingOriginalNode: (node: NodeDTO | null) => void;
  setNodeForm: (updater: NodeFormState | ((prev: NodeFormState) => NodeFormState)) => void;
  setKeygenBusy: (busy: boolean) => void;
  setModalError: (msg: string | null) => void;
  setModalNotice: (msg: string | null) => void;
  t?: TranslateFn;
}

export function createNodeModalController(
  api: WaygateApiClient,
  bindings: NodeModalControllerBindings
) {
  const tr = bindings.t ?? fallbackTranslate();
  return {
    openCreateNode() {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      bindings.setModalOpen(true);
    },
    openEditNode(node: NodeDTO) {
      bindings.sessionRef.current += 1;
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(node);
      bindings.setNodeForm(nodeToFormState(node));
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      bindings.setModalOpen(true);
    },
    closeNodeModal() {
      bindings.sessionRef.current += 1;
      bindings.setModalOpen(false);
      bindings.setKeygenBusy(false);
      bindings.setEditingOriginalNode(null);
      bindings.setNodeForm(emptyNodeForm());
      bindings.setModalError(null);
      bindings.setModalNotice(null);
    },
    async handleGenerateRealityKeys() {
      const session = bindings.sessionRef.current;
      bindings.setKeygenBusy(true);
      bindings.setModalError(null);
      bindings.setModalNotice(null);
      try {
        const pair = await api.generateRealityKeypair();
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setNodeForm((prev) => applyRealityKeypairToForm(prev, pair));
        bindings.setModalNotice(tr("nodes.keysGenerated"));
      } catch (err) {
        if (bindings.sessionRef.current !== session) {
          return;
        }
        bindings.setModalError(err instanceof Error ? err.message : tr("nodes.keysGenError"));
      } finally {
        if (bindings.sessionRef.current === session) {
          bindings.setKeygenBusy(false);
        }
      }
    }
  };
}
