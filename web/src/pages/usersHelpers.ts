import type {
  InitialSubscriptionInput,
  SlotDTO,
  SubscriptionCreateInput,
  SubscriptionDTO,
  SubscriptionPatchInput,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserCreateInput,
  UserDTO,
  UserPatchInput,
  UserStatus
} from "../api/types";
import type { TranslateFn } from "../i18n";
import { addDaysISO, fromDatetimeLocalValue, toDatetimeLocalValue } from "../utils/format";

export const GIB = 1024 * 1024 * 1024;
export type SubFormatKey = "vless" | "singbox" | "clash" | "html" | "json";
export type UsersViewMode = "by-user" | "all-subscriptions";

export interface UserAccountFormState {
  id: number | null;
  username: string;
  displayName: string;
  telegramId: string;
  status: UserStatus;
  note: string;
  createFirstSub: boolean;
  subName: string;
  subStatus: SubscriptionStatus;
  trafficLimitGiB: string;
  trafficResetStrategy: TrafficResetStrategy;
  expireAt: string;
  assignedSlot: string;
  allowDirect: boolean;
  chainIds: number[];
  chainsTouched: boolean;
  subNote: string;
}

export interface SubscriptionFormState {
  id: number | null;
  userId: string;
  userLocked: boolean;
  name: string;
  status: SubscriptionStatus;
  trafficLimitGiB: string;
  trafficResetStrategy: TrafficResetStrategy;
  expireAt: string;
  assignedSlot: string;
  allowDirect: boolean;
  assignedSlotTouched?: boolean;
  allowDirectTouched?: boolean;
  initialAssignedSlot?: string;
  initialAllowDirect?: boolean;
  chainIds: number[];
  chainsTouched: boolean;
  note: string;
}

export function emptyUserAccountForm(): UserAccountFormState {
  return {
    id: null,
    username: "",
    displayName: "",
    telegramId: "",
    status: "active",
    note: "",
    createFirstSub: true,
    subName: "default",
    subStatus: "active",
    trafficLimitGiB: "0",
    trafficResetStrategy: "month",
    expireAt: toDatetimeLocalValue(addDaysISO(null, 30)),
    assignedSlot: "0",
    allowDirect: true,
    chainIds: [],
    chainsTouched: false,
    subNote: ""
  };
}

export function userAccountToFormState(user: UserDTO): UserAccountFormState {
  return {
    ...emptyUserAccountForm(),
    id: user.id,
    username: user.username,
    displayName: user.display_name,
    telegramId: user.telegram_id,
    status: user.status,
    note: user.note,
    createFirstSub: false
  };
}

export function emptySubscriptionForm(userId?: number): SubscriptionFormState {
  return {
    id: null,
    userId: userId ? String(userId) : "",
    userLocked: Boolean(userId),
    name: "",
    status: "active",
    trafficLimitGiB: "0",
    trafficResetStrategy: "month",
    expireAt: toDatetimeLocalValue(addDaysISO(null, 30)),
    assignedSlot: "0",
    allowDirect: true,
    assignedSlotTouched: false,
    allowDirectTouched: false,
    chainIds: [],
    chainsTouched: false,
    note: ""
  };
}

export function subscriptionToFormState(sub: SubscriptionDTO): SubscriptionFormState {
  return {
    id: sub.id,
    userId: String(sub.user_id),
    userLocked: true,
    name: sub.name,
    status: sub.status,
    trafficLimitGiB:
      sub.traffic_limit_bytes > 0
        ? String(Math.round((sub.traffic_limit_bytes / GIB) * 100) / 100)
        : "0",
    trafficResetStrategy: sub.traffic_reset_strategy,
    expireAt: toDatetimeLocalValue(sub.expire_at),
    assignedSlot: String(sub.assigned_slot),
    allowDirect: sub.allow_direct,
    assignedSlotTouched: false,
    allowDirectTouched: false,
    initialAssignedSlot: String(sub.assigned_slot),
    initialAllowDirect: sub.allow_direct,
    chainIds: sub.chain_ids ?? sub.chains?.map((c) => c.chain_id) ?? [],
    chainsTouched: false,
    note: sub.note
  };
}

export function userStatusBadgeClass(status: UserStatus): string {
  return status === "active" ? "wg-badge-ok" : "wg-badge-warn";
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

export function resolveEgressRouteLabel(
  slotNum: number,
  slots: SlotDTO[],
  t: TranslateFn
): string {
  const found = slots.find((s) => s.slot === slotNum);
  const customLabel = found?.label.trim();
  if (customLabel) {
    return customLabel;
  }
  if (slotNum === 0) {
    return t("users.routeDirectDefault");
  }
  return t("users.routeUnlabeledFallback", { slot: slotNum });
}

export function buildCreateUserPayload(form: UserAccountFormState): UserCreateInput {
  const payload: UserCreateInput = {
    username: form.username.trim(),
    display_name: form.displayName.trim() || undefined,
    telegram_id: form.telegramId.trim() || undefined,
    status: form.status,
    note: form.note.trim() || undefined
  };
  if (form.createFirstSub) {
    const limitGiB = Number(form.trafficLimitGiB);
    const initialSub: InitialSubscriptionInput = {
      name: form.subName.trim() || "default",
      status: form.subStatus,
      traffic_limit_bytes:
        Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0,
      traffic_reset_strategy: form.trafficResetStrategy,
      expire_at: fromDatetimeLocalValue(form.expireAt),
      assigned_slot: Math.max(0, Math.round(Number(form.assignedSlot) || 0)),
      allow_direct: form.allowDirect,
      chain_ids: form.chainsTouched || form.chainIds.length > 0 ? form.chainIds : undefined,
      note: form.subNote.trim() || undefined
    };
    payload.initial_subscription = initialSub;
  }
  return payload;
}

export function buildPatchUserPayload(form: UserAccountFormState): UserPatchInput {
  return {
    username: form.username.trim(),
    display_name: form.displayName.trim(),
    telegram_id: form.telegramId.trim(),
    status: form.status,
    note: form.note.trim()
  };
}

export function buildSubscriptionCreatePayload(
  form: SubscriptionFormState
): SubscriptionCreateInput {
  const limitGiB = Number(form.trafficLimitGiB);
  return {
    user_id: Number(form.userId),
    name: form.name.trim() || "default",
    status: form.status,
    traffic_limit_bytes:
      Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0,
    traffic_reset_strategy: form.trafficResetStrategy,
    expire_at: fromDatetimeLocalValue(form.expireAt),
    assigned_slot: Math.max(0, Math.round(Number(form.assignedSlot) || 0)),
    allow_direct: form.allowDirect,
    chain_ids: form.chainsTouched || form.chainIds.length > 0 ? form.chainIds : undefined,
    note: form.note.trim()
  };
}

export function buildSubscriptionPatchPayload(
  form: SubscriptionFormState
): SubscriptionPatchInput {
  const limitGiB = Number(form.trafficLimitGiB);
  const slotEdited =
    form.assignedSlotTouched === true ||
    (form.initialAssignedSlot !== undefined && form.assignedSlot !== form.initialAssignedSlot);
  const directEdited =
    form.allowDirectTouched === true ||
    (form.initialAllowDirect !== undefined && form.allowDirect !== form.initialAllowDirect);
  return {
    name: form.name.trim() || "default",
    status: form.status,
    traffic_limit_bytes:
      Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0,
    traffic_reset_strategy: form.trafficResetStrategy,
    expire_at: fromDatetimeLocalValue(form.expireAt),
    assigned_slot: slotEdited
      ? Math.max(0, Math.round(Number(form.assignedSlot) || 0))
      : undefined,
    allow_direct: directEdited ? form.allowDirect : undefined,
    chain_ids: form.chainsTouched ? form.chainIds : undefined,
    note: form.note.trim()
  };
}

export function filterUsersAndSubscriptions(
  users: UserDTO[],
  subscriptions: SubscriptionDTO[],
  search: string,
  statusFilter: string,
  slotFilter: string
) {
  const q = search.trim().toLowerCase();
  const filteredSubscriptions = subscriptions.filter((sub) => {
    if (statusFilter !== "all" && sub.status !== statusFilter) {
      return false;
    }
    if (slotFilter !== "all" && String(sub.assigned_slot) !== slotFilter) {
      return false;
    }
    if (!q) {
      return true;
    }
    return (
      sub.name.toLowerCase().includes(q) ||
      sub.username.toLowerCase().includes(q) ||
      sub.user_display_name.toLowerCase().includes(q) ||
      sub.note.toLowerCase().includes(q)
    );
  });

  const subsByUserId = new Map<number, SubscriptionDTO[]>();
  for (const sub of filteredSubscriptions) {
    const list = subsByUserId.get(sub.user_id) ?? [];
    list.push(sub);
    subsByUserId.set(sub.user_id, list);
  }

  const filteredUsers = users.filter((u) => {
    const hasMatchingSubs = (subsByUserId.get(u.id)?.length ?? 0) > 0;
    if (slotFilter !== "all" && !hasMatchingSubs) {
      return false;
    }
    if (statusFilter !== "all" && u.status !== statusFilter && !hasMatchingSubs) {
      return false;
    }
    if (!q) {
      return true;
    }
    return (
      u.username.toLowerCase().includes(q) ||
      u.display_name.toLowerCase().includes(q) ||
      u.telegram_id.toLowerCase().includes(q) ||
      u.note.toLowerCase().includes(q) ||
      hasMatchingSubs
    );
  });

  return { filteredSubscriptions, subsByUserId, filteredUsers };
}
