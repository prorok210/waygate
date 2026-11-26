import type {
  InitialSubscriptionInput,
  SubscriptionDTO,
  SubscriptionPatchInput,
  SubscriptionStatus,
  TrafficResetStrategy
} from "../api/types";
import { addDaysISO, fromDatetimeLocalValue, toDatetimeLocalValue } from "../utils/format";

export const GIB = 1024 * 1024 * 1024;
export type SubFormatKey = "vless" | "singbox" | "clash" | "html";

export interface UserFormState {
  id: number | null;
  username: string;
  status: SubscriptionStatus;
  trafficLimitGiB: string;
  trafficResetStrategy: TrafficResetStrategy;
  expireAt: string;
  assignedSlot: string;
  allowDirect: boolean;
  note: string;
}

export function emptyUserForm(): UserFormState {
  return {
    id: null,
    username: "",
    status: "active",
    trafficLimitGiB: "0",
    trafficResetStrategy: "month",
    expireAt: toDatetimeLocalValue(addDaysISO(null, 30)),
    assignedSlot: "0",
    allowDirect: true,
    note: ""
  };
}

export function userToFormState(user: SubscriptionDTO): UserFormState {
  return {
    id: user.id,
    username: user.username,
    status: user.status,
    trafficLimitGiB:
      user.traffic_limit_bytes > 0
        ? String(Math.round((user.traffic_limit_bytes / GIB) * 100) / 100)
        : "0",
    trafficResetStrategy: user.traffic_reset_strategy,
    expireAt: toDatetimeLocalValue(user.expire_at),
    assignedSlot: String(user.assigned_slot),
    allowDirect: user.allow_direct,
    note: user.note
  };
}

export function statusBadgeClass(status: SubscriptionStatus): string {
  switch (status) {
    case "active":
      return "wg-badge-ok";
    case "disabled":
      return "wg-badge-warn";
    case "expired":
    case "limited":
      return "wg-badge-danger";
  }
}

export function buildUserPayload(
  formState: UserFormState
): InitialSubscriptionInput & SubscriptionPatchInput {
  const limitGiB = Number(formState.trafficLimitGiB);
  const trafficLimitBytes =
    Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0;
  const assignedSlot = Math.max(0, Math.round(Number(formState.assignedSlot) || 0));
  const expireAt = fromDatetimeLocalValue(formState.expireAt);

  return {
    status: formState.status,
    traffic_limit_bytes: trafficLimitBytes,
    traffic_reset_strategy: formState.trafficResetStrategy,
    expire_at: expireAt,
    assigned_slot: assignedSlot,
    allow_direct: formState.allowDirect,
    note: formState.note.trim()
  };
}

export function buildUserListParams(
  statusFilter: string,
  slotFilter: string
): { status?: string; slot?: number } {
  const params: { status?: string; slot?: number } = {};
  if (statusFilter !== "all") {
    params.status = statusFilter;
  }
  if (slotFilter !== "all") {
    const parsed = Number(slotFilter);
    if (Number.isInteger(parsed) && parsed >= 0) {
      params.slot = parsed;
    }
  }
  return params;
}
