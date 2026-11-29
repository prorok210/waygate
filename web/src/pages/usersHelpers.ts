import type {
  InitialSubscriptionInput,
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
import type { Lang } from "../i18n";
import { fromDatetimeLocalValue, toDatetimeLocalValue, toSafeHttpUrl } from "../utils/format";

export const GIB = 1024 * 1024 * 1024;
export type SubFormatKey = "vless" | "singbox" | "clash" | "html" | "json";
export type UsersViewMode = "by-user" | "all-subscriptions";

export interface ClientDeepLink {
  id: "happ" | "hiddify" | "v2rayn" | "clash";
  name: string;
  tag: string;
  href: string | null;
}

const USERS_EXTRA_I18N = {
  kpiTotalUsers: { en: "Total Users", ru: "Всего пользователей" },
  kpiActiveSubs: { en: "Active Subscriptions", ru: "Активные подписки" },
  kpiOnlineNow: { en: "Connected Now", ru: "Сейчас онлайн" },
  kpiTotalTraffic: { en: "Total Traffic", ru: "Общий трафик" },
  kpiUsersActiveMeta: { en: "{{active}} active", ru: "{{active}} акт." },
  kpiSubsTotalMeta: { en: "{{total}} total profiles", ru: "{{total}} всего профилей" },
  kpiOnlineSubMeta: { en: "Active client sessions", ru: "Активные клиентские сессии" },
  kpiTrafficMeta: { en: "Across all subscriptions", ru: "По всем подпискам" },
  colConnectedIp: { en: "Connected IP", ru: "IP подключения" },
  colSubscription: { en: "Subscription", ru: "Подписка" },
  colSubscriptionProfile: { en: "Subscription Profile", ru: "Профиль подписки" },
  statusOffline: { en: "Offline", ru: "Офлайн" },
  statusOnline: { en: "Online", ru: "Онлайн" },
  searchPlaceholder: {
    en: "Search by username, display name, subscription, IP, or note…",
    ru: "Поиск по логину, имени, подписке, IP или заметке…"
  },
  actionExtend: { en: "Extend", ru: "Продлить" },
  extendModalTitle: { en: "Extend Subscription", ru: "Продлить подписку" },
  extendDurationLabel: { en: "Extension duration (days)", ru: "Срок продления (дней)" },
  extendCurrentExpiry: { en: "Current expiry", ru: "Текущий срок" },
  extendNewExpiry: { en: "New expiry", ru: "Новый срок" },
  subExtendedDays: {
    en: 'Extended "{{name}}" by {{days}} days.',
    ru: "Срок действия «{{name}}» продлён на {{days}} дн."
  },
  drawerDeepLinksLabel: { en: "Quick Client Import", ru: "Быстрый импорт в клиенты" },
  drawerDeepLinksDisabledHint: {
    en: "Set a public HTTPS Subscription Base URL in Settings → General to enable one-click client links.",
    ru: "Укажите публичный HTTPS-адрес подписок в «Настройки → Общие», чтобы включить ссылки быстрого импорта."
  },
  drawerOpenSubPage: { en: "Open Sub Page", ru: "Открыть страницу" },
  drawerQrHint: {
    en: "Scan with your VPN client camera to import this subscription.",
    ru: "Отсканируйте камерой VPN-клиента для импорта подписки."
  },
  drawerXrayEmail: { en: "Xray ID", ru: "Xray ID" },
  openInspectorAria: { en: "Inspect QR & links", ru: "Открыть QR и ссылки" }
} as const;

export type UsersExtraLabelKey = keyof typeof USERS_EXTRA_I18N;

export function usersLabel(
  lang: Lang,
  key: UsersExtraLabelKey,
  vars?: Record<string, string | number>
): string {
  const entry = USERS_EXTRA_I18N[key];
  let out: string = lang === "ru" ? entry.ru : entry.en;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      out = out.replaceAll(`{{${k}}}`, String(v));
    }
  }
  return out;
}

export function getUserInitials(displayName: string, username: string): string {
  const source = (displayName || username).trim();
  if (!source) {
    return "?";
  }
  const parts = source.split(/[\s._-]+/).filter(Boolean);
  if (parts.length >= 2) {
    return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
  }
  return source.slice(0, 2).toUpperCase();
}

export function buildClientDeepLinks(
  subUrl: string | undefined,
  profileName: string
): ClientDeepLink[] {
  const safeUrl = toSafeHttpUrl(subUrl);
  if (!safeUrl) {
    return [
      { id: "happ", name: "Happ", tag: "iOS / Android", href: null },
      { id: "hiddify", name: "Hiddify", tag: "Cross-platform", href: null },
      { id: "v2rayn", name: "v2rayN", tag: "Windows / Android", href: null },
      { id: "clash", name: "Clash Meta", tag: "Mihomo YAML", href: null }
    ];
  }
  const encodedUrl = encodeURIComponent(safeUrl);
  const encodedName = encodeURIComponent(profileName.trim() || "Waygate");
  return [
    { id: "happ", name: "Happ", tag: "iOS / Android", href: `happ://add/${safeUrl}` },
    {
      id: "hiddify",
      name: "Hiddify",
      tag: "Cross-platform",
      href: `hiddify://import/${safeUrl}`
    },
    {
      id: "v2rayn",
      name: "v2rayN",
      tag: "Windows / Android",
      href: `v2rayng://install-sub?url=${encodedUrl}`
    },
    {
      id: "clash",
      name: "Clash Meta",
      tag: "Mihomo YAML",
      href: `clash://install-config?url=${encodedUrl}&name=${encodedName}`
    }
  ];
}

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
    expireAt: "",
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
    expireAt: "",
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
    chain_ids: form.chainsTouched || form.chainIds.length > 0 ? form.chainIds : undefined,
    note: form.note.trim()
  };
}

export function buildSubscriptionPatchPayload(
  form: SubscriptionFormState
): SubscriptionPatchInput {
  const limitGiB = Number(form.trafficLimitGiB);
  return {
    name: form.name.trim() || "default",
    status: form.status,
    traffic_limit_bytes:
      Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0,
    traffic_reset_strategy: form.trafficResetStrategy,
    expire_at: fromDatetimeLocalValue(form.expireAt),
    chain_ids: form.chainsTouched ? form.chainIds : undefined,
    note: form.note.trim()
  };
}

export function filterUsersAndSubscriptions(
  users: UserDTO[],
  subscriptions: SubscriptionDTO[],
  search: string,
  statusFilter: string
) {
  const q = search.trim().toLowerCase();
  const filteredSubscriptions = subscriptions.filter((sub) => {
    if (statusFilter !== "all" && sub.status !== statusFilter) {
      return false;
    }
    if (!q) {
      return true;
    }
    return (
      sub.name.toLowerCase().includes(q) ||
      sub.username.toLowerCase().includes(q) ||
      sub.user_display_name.toLowerCase().includes(q) ||
      (sub.connected_ip ?? "").toLowerCase().includes(q) ||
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
      (u.connected_ip ?? "").toLowerCase().includes(q) ||
      u.note.toLowerCase().includes(q) ||
      hasMatchingSubs
    );
  });

  return { filteredSubscriptions, subsByUserId, filteredUsers };
}
