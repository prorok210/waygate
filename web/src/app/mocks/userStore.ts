import type {
  CreateSubscriptionRequest,
  CreateUserRequest,
  PatchSubscriptionRequest,
  PatchUserRequest,
  SubscriptionChainDTO,
  SubscriptionDTO,
  UserDTO,
  UserDetailDTO,
} from '@/api/types';
import { MOCK_CHAINS, MOCK_SUBSCRIPTIONS, MOCK_USERS, STORY_NOW } from './fixtures';
import type { MockSubscriptionDTO } from './fixtures';

let usersState: UserDTO[] = [];
let subsState: MockSubscriptionDTO[] = [];
let nextUserId = 100;
let nextSubId = 100;

function cloneUser(u: UserDTO): UserDTO {
  return { ...u };
}

function cloneSub(s: MockSubscriptionDTO): MockSubscriptionDTO {
  return {
    ...s,
    chain_ids: [...s.chain_ids],
    chains: s.chains.map((c) => ({ ...c })),
    online_ips: s.online_ips ? [...s.online_ips] : undefined,
  };
}

function ensureInitialized(): void {
  if (usersState.length === 0 && subsState.length === 0) {
    resetMockUserStore();
  }
}

function resolveChainRefs(chainIds: readonly number[] | undefined): SubscriptionChainDTO[] {
  if (!chainIds || chainIds.length === 0) return [];
  return chainIds.map((chainId, index) => {
    const chain = MOCK_CHAINS.find((c) => c.id === chainId);
    return {
      chain_id: chainId,
      chain_name: chain?.name ?? `chain-${chainId}`,
      chain_label: chain?.label ?? `Chain ${chainId}`,
      client_uuid: `11111111-2222-4333-8444-${String(chainId * 100 + index).padStart(12, '0')}`,
    };
  });
}

function recomputeUserAggregates(userId: number): void {
  const user = usersState.find((u) => u.id === userId);
  if (!user) return;
  const owned = subsState.filter((s) => s.user_id === userId);
  user.subscriptions_count = owned.length;
  user.active_subscriptions_count = owned.filter((s) => s.status === 'active').length;
  user.total_traffic_used_bytes = owned.reduce((acc, s) => acc + s.traffic_used_bytes, 0);
  const hasUnlimited = owned.some((s) => s.traffic_limit_bytes <= 0);
  user.total_traffic_limit_bytes = hasUnlimited
    ? 0
    : owned.reduce((acc, s) => acc + s.traffic_limit_bytes, 0);
  user.connected_ip = owned.find((s) => s.connected_ip)?.connected_ip ?? null;
}

export function resetMockUserStore(): void {
  usersState = MOCK_USERS.map(cloneUser);
  subsState = MOCK_SUBSCRIPTIONS.map(cloneSub);
  nextUserId = Math.max(100, ...usersState.map((u) => u.id + 1));
  nextSubId = Math.max(100, ...subsState.map((s) => s.id + 1));
}

export function listMockUsers(status?: string | null): UserDTO[] {
  ensureInitialized();
  const filtered = status ? usersState.filter((u) => u.status === status) : usersState;
  return filtered.map(cloneUser);
}

export function getMockUserDetail(userId: number): UserDetailDTO | null {
  ensureInitialized();
  const user = usersState.find((u) => u.id === userId);
  if (!user) return null;
  return {
    ...cloneUser(user),
    subscriptions: subsState.filter((s) => s.user_id === userId).map(cloneSub),
  };
}

export function createMockUser(body: Partial<CreateUserRequest>): { user?: UserDTO; conflict?: string } {
  ensureInitialized();
  const username = (body.username ?? '').trim() || `user-${nextUserId}`;
  if (usersState.some((u) => u.username.toLowerCase() === username.toLowerCase())) {
    return { conflict: 'username already exists' };
  }
  const id = nextUserId++;
  const created: UserDTO = {
    id,
    username,
    display_name: body.display_name?.trim() ?? '',
    telegram_id: body.telegram_id?.trim() ?? '',
    note: body.note?.trim() ?? '',
    status: 'active',
    connected_ip: null,
    subscriptions_count: 0,
    active_subscriptions_count: 0,
    total_traffic_limit_bytes: 0,
    total_traffic_used_bytes: 0,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  usersState.push(created);

  if (body.initial_subscription) {
    createMockSubscription({
      ...body.initial_subscription,
      user_id: id,
    });
  }

  return { user: cloneUser(usersState.find((u) => u.id === id)!) };
}

export function patchMockUser(
  userId: number,
  patch: Partial<PatchUserRequest>,
): { user?: UserDTO; notFound?: boolean; conflict?: string } {
  ensureInitialized();
  const idx = usersState.findIndex((u) => u.id === userId);
  if (idx < 0) return { notFound: true };
  const current = usersState[idx]!;
  if (
    typeof patch.username === 'string' &&
    usersState.some((u) => u.id !== userId && u.username.toLowerCase() === patch.username!.toLowerCase())
  ) {
    return { conflict: 'username already exists' };
  }
  const updated: UserDTO = {
    ...current,
    username: patch.username ?? current.username,
    display_name: patch.display_name !== undefined ? (patch.display_name ?? '') : current.display_name,
    telegram_id: patch.telegram_id !== undefined ? (patch.telegram_id ?? '') : current.telegram_id,
    note: patch.note !== undefined ? (patch.note ?? '') : current.note,
    status: patch.status ?? current.status,
    updated_at: STORY_NOW,
  };
  usersState[idx] = updated;
  for (const sub of subsState) {
    if (sub.user_id === userId) {
      sub.username = updated.username;
      sub.user_display_name = updated.display_name;
      sub.user_status = updated.status;
    }
  }
  return { user: cloneUser(updated) };
}

export function deleteMockUser(userId: number): boolean {
  ensureInitialized();
  const idx = usersState.findIndex((u) => u.id === userId);
  if (idx < 0) return false;
  usersState.splice(idx, 1);
  subsState = subsState.filter((s) => s.user_id !== userId);
  return true;
}

export function listMockSubscriptions(filters?: {
  userId?: number | null;
  status?: string | null;
}): MockSubscriptionDTO[] {
  ensureInitialized();
  let items = subsState;
  if (filters?.userId) items = items.filter((s) => s.user_id === filters.userId);
  if (filters?.status) items = items.filter((s) => s.status === filters.status);
  return items.map(cloneSub);
}

export function getMockSubscription(subId: number): MockSubscriptionDTO | null {
  ensureInitialized();
  const sub = subsState.find((s) => s.id === subId);
  return sub ? cloneSub(sub) : null;
}

export function createMockSubscription(body: Partial<CreateSubscriptionRequest>): MockSubscriptionDTO {
  ensureInitialized();
  const id = nextSubId++;
  const userId = body.user_id ?? usersState[0]?.id ?? 1;
  const owner = usersState.find((u) => u.id === userId);
  const name = (body.name ?? '').trim() || 'default';
  const chainIds = [...(body.chain_ids ?? [])];
  const token = `example-sub-token-${id}`;
  const created: MockSubscriptionDTO = {
    id,
    user_id: userId,
    username: owner?.username ?? 'user',
    user_display_name: owner?.display_name ?? '',
    user_status: owner?.status ?? 'active',
    name,
    note: body.note ?? '',
    status: 'active',
    vless_uuid: `11111111-2222-4333-8444-${String(id).padStart(12, '0')}`,
    xray_email: `${owner?.username ?? 'user'}/${name}`,
    sub_token: token,
    sub_url: `https://sub.example.com/sub/${token}`,
    chain_ids: chainIds,
    chains: resolveChainRefs(chainIds),
    connected_ip: null,
    online_ips: [],
    traffic_limit_bytes: body.traffic_limit_bytes ?? 0,
    traffic_used_bytes: 0,
    traffic_reset_strategy: body.traffic_reset_strategy ?? 'none',
    last_reset_at: null,
    expire_at: body.expire_at ?? null,
    created_at: STORY_NOW,
    updated_at: STORY_NOW,
  };
  subsState.push(created);
  recomputeUserAggregates(userId);
  return cloneSub(created);
}

export function patchMockSubscription(
  subId: number,
  patch: Partial<PatchSubscriptionRequest>,
): SubscriptionDTO | null {
  ensureInitialized();
  const idx = subsState.findIndex((s) => s.id === subId);
  if (idx < 0) return null;
  const current = subsState[idx]!;
  const nextChainIds = patch.chain_ids !== undefined ? [...patch.chain_ids] : current.chain_ids;
  const updated: MockSubscriptionDTO = {
    ...current,
    name: patch.name ?? current.name,
    status: patch.status ?? current.status,
    traffic_limit_bytes:
      patch.traffic_limit_bytes !== undefined ? patch.traffic_limit_bytes : current.traffic_limit_bytes,
    traffic_used_bytes: patch.reset_traffic ? 0 : current.traffic_used_bytes,
    traffic_reset_strategy: patch.traffic_reset_strategy ?? current.traffic_reset_strategy,
    expire_at: patch.expire_at !== undefined ? patch.expire_at : current.expire_at,
    note: patch.note !== undefined ? (patch.note ?? '') : current.note,
    chain_ids: nextChainIds,
    chains: patch.chain_ids !== undefined ? resolveChainRefs(nextChainIds) : current.chains,
    xray_email: `${current.username}/${patch.name ?? current.name}`,
    updated_at: STORY_NOW,
  };
  subsState[idx] = updated;
  recomputeUserAggregates(current.user_id);
  return cloneSub(updated);
}

export function rotateMockSubscriptionToken(subId: number): MockSubscriptionDTO | null {
  ensureInitialized();
  const idx = subsState.findIndex((s) => s.id === subId);
  if (idx < 0) return null;
  const current = subsState[idx]!;
  const nextToken = `${current.sub_token}-rot`;
  const updated: MockSubscriptionDTO = {
    ...current,
    sub_token: nextToken,
    sub_url: `https://sub.example.com/sub/${nextToken}`,
    updated_at: STORY_NOW,
  };
  subsState[idx] = updated;
  return cloneSub(updated);
}

export function deleteMockSubscription(subId: number): boolean {
  ensureInitialized();
  const idx = subsState.findIndex((s) => s.id === subId);
  if (idx < 0) return false;
  const [removed] = subsState.splice(idx, 1);
  if (removed) recomputeUserAggregates(removed.user_id);
  return true;
}
