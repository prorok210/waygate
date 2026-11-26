import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { SubscriptionDTO, SubscriptionStatus, UserSubscriptionDTO } from "../api/types";
import { PlusIcon, RefreshIcon } from "../components/Icons";
import { StatusBanners } from "../components/StatusBanners";
import { addDaysISO, copyTextToClipboard } from "../utils/format";
import {
  buildUserListParams,
  buildUserPayload,
  emptyUserForm,
  userToFormState,
  type SubFormatKey,
  type UserFormState
} from "./usersHelpers";
import { SubscriptionModal, UserFormModal, UsersTable } from "./UsersSections";

interface UsersPageProps {
  api: WaygateApiClient;
  initialUsers?: SubscriptionDTO[];
  initialSubscription?: {
    user: SubscriptionDTO;
    data: UserSubscriptionDTO;
  } | null;
  initialEditingUser?: SubscriptionDTO | null;
}

function useUsersData(api: WaygateApiClient, initialUsers?: SubscriptionDTO[]) {
  const [users, setUsers] = useState<SubscriptionDTO[]>(initialUsers ?? []);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [slotFilter, setSlotFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadUsers = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.listSubscriptions(buildUserListParams(statusFilter, slotFilter));
      setUsers(res.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить пользователей");
    } finally {
      setLoading(false);
    }
  }, [api, slotFilter, statusFilter]);

  useEffect(() => {
    if (initialUsers) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.listSubscriptions(buildUserListParams(statusFilter, slotFilter));
        if (!cancelled) {
          setError(null);
          setUsers(res.items);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "Не удалось загрузить пользователей");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialUsers, slotFilter, statusFilter]);

  const availableSlots = useMemo(() => {
    const set = new Set<number>([0]);
    for (const u of users) {
      set.add(u.assigned_slot);
    }
    return Array.from(set).sort((a, b) => a - b);
  }, [users]);

  const filteredUsers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return users.filter((u) => {
      if (statusFilter !== "all" && u.status !== statusFilter) {
        return false;
      }
      if (slotFilter !== "all" && String(u.assigned_slot) !== slotFilter) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        u.username.toLowerCase().includes(q) ||
        u.note.toLowerCase().includes(q) ||
        u.vless_uuid.toLowerCase().includes(q)
      );
    });
  }, [search, slotFilter, statusFilter, users]);

  return {
    users,
    search,
    setSearch,
    statusFilter,
    setStatusFilter,
    slotFilter,
    setSlotFilter,
    loading,
    error,
    setError,
    loadUsers,
    availableSlots,
    filteredUsers
  };
}

function useUserModals(
  api: WaygateApiClient,
  loadUsers: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void,
  initialEditingUser: SubscriptionDTO | null,
  initialSubscription: { user: SubscriptionDTO; data: UserSubscriptionDTO } | null
) {
  const [formOpen, setFormOpen] = useState(initialEditingUser !== null);
  const [formState, setFormState] = useState<UserFormState>(
    initialEditingUser ? userToFormState(initialEditingUser) : emptyUserForm()
  );
  const [saving, setSaving] = useState(false);

  const [subModalUser, setSubModalUser] = useState<SubscriptionDTO | null>(
    initialSubscription?.user ?? null
  );
  const [subData, setSubData] = useState<UserSubscriptionDTO | null>(
    initialSubscription?.data ?? null
  );
  const [subLoading, setSubLoading] = useState(false);
  const [subTab, setSubTab] = useState<SubFormatKey>("vless");

  async function handleSubmitUser(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);
    const payload = buildUserPayload(formState);
    const username = formState.username.trim();
    try {
      if (formState.id === null) {
        await api.createUser({
          username,
          initial_subscription: {
            name: "default",
            ...payload
          }
        });
        setNotice(`Пользователь «${username}» создан.`);
      } else {
        await api.updateSubscription(formState.id, payload);
        setNotice(`Пользователь «${username}» обновлён.`);
      }
      setFormOpen(false);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения пользователя");
    } finally {
      setSaving(false);
    }
  }

  async function handleOpenSubscription(user: SubscriptionDTO) {
    setSubModalUser(user);
    setSubData(null);
    setSubTab("vless");
    setSubLoading(true);
    setError(null);
    try {
      setSubData(await api.getSubscriptionLinks(user.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить подписку");
    } finally {
      setSubLoading(false);
    }
  }

  return {
    formOpen,
    setFormOpen,
    formState,
    setFormState,
    saving,
    subModalUser,
    setSubModalUser,
    subData,
    setSubData,
    subLoading,
    subTab,
    setSubTab,
    handleSubmitUser,
    handleOpenSubscription
  };
}

function useUserRowActions(
  api: WaygateApiClient,
  loadUsers: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void
) {
  async function runAction(
    action: () => Promise<unknown>,
    successMsg: string,
    fallbackErr: string
  ) {
    setError(null);
    try {
      await action();
      setNotice(successMsg);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : fallbackErr);
    }
  }

  function handleExtend30d(user: SubscriptionDTO) {
    void runAction(
      () =>
        api.updateSubscription(user.id, {
          expire_at: addDaysISO(user.expire_at, 30),
          status: user.status === "expired" ? "active" : user.status
        }),
      `Срок действия «${user.username}» продлён на +30 дней.`,
      "Не удалось продлить срок"
    );
  }

  function handleResetTraffic(user: SubscriptionDTO) {
    void runAction(
      () =>
        api.updateSubscription(user.id, {
          reset_traffic: true,
          status: user.status === "limited" ? "active" : user.status
        }),
      `Счётчик трафика «${user.username}» сброшен.`,
      "Не удалось сбросить трафик"
    );
  }

  function handleToggleStatus(user: SubscriptionDTO) {
    const nextStatus: SubscriptionStatus = user.status === "disabled" ? "active" : "disabled";
    void runAction(
      () => api.updateSubscription(user.id, { status: nextStatus }),
      `Пользователь «${user.username}» ${nextStatus === "active" ? "включён" : "отключён"}.`,
      "Не удалось изменить статус"
    );
  }

  function handleRotateToken(user: SubscriptionDTO) {
    void runAction(
      () => api.rotateSubscriptionToken(user.id),
      `sub_token для «${user.username}» перевыпущен.`,
      "Не удалось перевыпустить токен"
    );
  }

  function handleDelete(user: SubscriptionDTO) {
    void runAction(
      () => api.deleteSubscription(user.id),
      `Пользователь «${user.username}» удалён.`,
      "Не удалось удалить пользователя"
    );
  }

  return {
    handleExtend30d,
    handleResetTraffic,
    handleToggleStatus,
    handleRotateToken,
    handleDelete
  };
}

function UsersFilterBar(props: {
  search: string;
  statusFilter: string;
  slotFilter: string;
  availableSlots: number[];
  onSearchChange: (val: string) => void;
  onStatusChange: (val: string) => void;
  onSlotChange: (val: string) => void;
}) {
  return (
    <div className="wg-filters" style={{ marginBottom: 14 }}>
      <input
        aria-label="Поиск пользователей"
        className="wg-input"
        type="search"
        value={props.search}
        onChange={(e) => props.onSearchChange(e.target.value)}
        placeholder="Поиск по логину, заметке, UUID…"
      />
      <select
        aria-label="Фильтр статуса пользователей"
        className="wg-select"
        value={props.statusFilter}
        onChange={(e) => props.onStatusChange(e.target.value)}
      >
        <option value="all">Все статусы</option>
        <option value="active">active</option>
        <option value="disabled">disabled</option>
        <option value="expired">expired</option>
        <option value="limited">limited</option>
      </select>
      <select
        aria-label="Фильтр слота пользователей"
        className="wg-select"
        value={props.slotFilter}
        onChange={(e) => props.onSlotChange(e.target.value)}
      >
        <option value="all">Все слоты</option>
        {props.availableSlots.map((slot) => (
          <option key={slot} value={String(slot)}>
            {slot === 0 ? "Slot 0 (Direct)" : `Slot ${slot}`}
          </option>
        ))}
      </select>
    </div>
  );
}

export function UsersPage({
  api,
  initialUsers,
  initialSubscription = null,
  initialEditingUser = null
}: UsersPageProps) {
  const [notice, setNotice] = useState<string | null>(null);
  const data = useUsersData(api, initialUsers);
  const modals = useUserModals(
    api,
    data.loadUsers,
    data.setError,
    setNotice,
    initialEditingUser,
    initialSubscription
  );
  const rowActions = useUserRowActions(api, data.loadUsers, data.setError, setNotice);

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    setNotice(ok ? `${label} скопировано.` : "Не удалось скопировать в буфер обмена.");
  }

  return (
    <>
      <StatusBanners
        error={data.error}
        notice={notice}
        onDismissError={() => data.setError(null)}
        onDismissNotice={() => setNotice(null)}
      />

      <section className="wg-card" aria-label="Пользователи и подписки">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Пользователи и подписки</h2>
            <p className="wg-card-subtitle">
              Всего показано: {data.filteredUsers.length} из {data.users.length}
            </p>
          </div>
          <div className="wg-btn-group">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={data.loading}
              onClick={() => void data.loadUsers()}
            >
              <RefreshIcon size={14} />
              Обновить
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={() => {
                modals.setFormState(emptyUserForm());
                modals.setFormOpen(true);
              }}
            >
              <PlusIcon size={14} />
              Создать пользователя
            </button>
          </div>
        </div>

        <UsersFilterBar
          search={data.search}
          statusFilter={data.statusFilter}
          slotFilter={data.slotFilter}
          availableSlots={data.availableSlots}
          onSearchChange={data.setSearch}
          onStatusChange={data.setStatusFilter}
          onSlotChange={data.setSlotFilter}
        />

        <UsersTable
          users={data.filteredUsers}
          onOpenSubscription={(user) => void modals.handleOpenSubscription(user)}
          onCopyUrl={(url, label) => void handleCopy(url, label)}
          onExtend30d={rowActions.handleExtend30d}
          onEdit={(user) => {
            modals.setFormState(userToFormState(user));
            modals.setFormOpen(true);
          }}
          onResetTraffic={rowActions.handleResetTraffic}
          onToggleStatus={rowActions.handleToggleStatus}
          onRotateToken={rowActions.handleRotateToken}
          onDelete={rowActions.handleDelete}
        />
      </section>

      <UserFormModal
        open={modals.formOpen}
        formState={modals.formState}
        saving={modals.saving}
        onChange={modals.setFormState}
        onClose={() => modals.setFormOpen(false)}
        onSubmit={(event) => void modals.handleSubmitUser(event)}
      />

      <SubscriptionModal
        user={modals.subModalUser}
        subData={modals.subData}
        loading={modals.subLoading}
        subTab={modals.subTab}
        onTabChange={modals.setSubTab}
        onCopy={(text, label) => void handleCopy(text, label)}
        onClose={() => {
          modals.setSubModalUser(null);
          modals.setSubData(null);
        }}
      />
    </>
  );
}
