import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  TrafficResetStrategy,
  UserCreateInput,
  UserDTO,
  UserPatchInput,
  UserStatus,
  UserSubscriptionDTO
} from "../api/types";
import { CopyIcon, PlusIcon, QrIcon, RefreshIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { SafeQrImage } from "../components/SafeQrImage";
import {
  addDaysISO,
  calcUsagePercent,
  copyTextToClipboard,
  formatBytes,
  formatDateTime,
  fromDatetimeLocalValue,
  toDatetimeLocalValue,
  toSafeHttpUrl
} from "../utils/format";

interface UsersPageProps {
  api: WaygateApiClient;
  initialUsers?: UserDTO[];
  initialSubscription?: {
    user: UserDTO;
    data: UserSubscriptionDTO;
  } | null;
  initialEditingUser?: UserDTO | null;
}

const GIB = 1024 * 1024 * 1024;
type SubFormatKey = "vless" | "singbox" | "clash" | "html";

interface UserFormState {
  id: number | null;
  username: string;
  status: UserStatus;
  trafficLimitGiB: string;
  trafficResetStrategy: TrafficResetStrategy;
  expireAt: string;
  assignedSlot: string;
  allowDirect: boolean;
  note: string;
}

function emptyUserForm(): UserFormState {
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

function userToFormState(user: UserDTO): UserFormState {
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

function statusBadgeClass(status: UserStatus): string {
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

export function UsersPage({
  api,
  initialUsers,
  initialSubscription = null,
  initialEditingUser = null
}: UsersPageProps) {
  const [users, setUsers] = useState<UserDTO[]>(initialUsers ?? []);
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [slotFilter, setSlotFilter] = useState<string>("all");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [formOpen, setFormOpen] = useState(initialEditingUser !== null);
  const [formState, setFormState] = useState<UserFormState>(
    initialEditingUser ? userToFormState(initialEditingUser) : emptyUserForm()
  );
  const [saving, setSaving] = useState(false);

  const [subModalUser, setSubModalUser] = useState<UserDTO | null>(
    initialSubscription?.user ?? null
  );
  const [subData, setSubData] = useState<UserSubscriptionDTO | null>(
    initialSubscription?.data ?? null
  );
  const [subLoading, setSubLoading] = useState(false);
  const [subTab, setSubTab] = useState<SubFormatKey>("vless");

  const loadUsers = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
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
      const res = await api.listUsers(params);
      setUsers(res.items);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить пользователей");
    } finally {
      setLoading(false);
    }
  }, [api, slotFilter, statusFilter]);

  useEffect(() => {
    if (!initialUsers) {
      void loadUsers();
    }
  }, [initialUsers, loadUsers]);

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

  function openCreateModal() {
    setFormState(emptyUserForm());
    setFormOpen(true);
  }

  function openEditModal(user: UserDTO) {
    setFormState(userToFormState(user));
    setFormOpen(true);
  }

  async function handleSubmitUser(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(null);

    const limitGiB = Number(formState.trafficLimitGiB);
    const trafficLimitBytes =
      Number.isFinite(limitGiB) && limitGiB > 0 ? Math.round(limitGiB * GIB) : 0;
    const assignedSlot = Math.max(0, Math.round(Number(formState.assignedSlot) || 0));
    const expireAt = fromDatetimeLocalValue(formState.expireAt);

    try {
      if (formState.id === null) {
        const input: UserCreateInput = {
          username: formState.username.trim(),
          status: formState.status,
          traffic_limit_bytes: trafficLimitBytes,
          traffic_reset_strategy: formState.trafficResetStrategy,
          expire_at: expireAt,
          assigned_slot: assignedSlot,
          allow_direct: formState.allowDirect,
          note: formState.note.trim()
        };
        await api.createUser(input);
        setNotice(`Пользователь «${input.username}» создан.`);
      } else {
        const patch: UserPatchInput = {
          username: formState.username.trim(),
          status: formState.status,
          traffic_limit_bytes: trafficLimitBytes,
          traffic_reset_strategy: formState.trafficResetStrategy,
          expire_at: expireAt,
          assigned_slot: assignedSlot,
          allow_direct: formState.allowDirect,
          note: formState.note.trim()
        };
        await api.updateUser(formState.id, patch);
        setNotice(`Пользователь «${patch.username}» обновлён.`);
      }
      setFormOpen(false);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка сохранения пользователя");
    } finally {
      setSaving(false);
    }
  }

  async function handleExtend30d(user: UserDTO) {
    setError(null);
    try {
      await api.updateUser(user.id, {
        expire_at: addDaysISO(user.expire_at, 30),
        status: user.status === "expired" ? "active" : user.status
      });
      setNotice(`Срок действия «${user.username}» продлён на +30 дней.`);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось продлить срок");
    }
  }

  async function handleResetTraffic(user: UserDTO) {
    setError(null);
    try {
      await api.updateUser(user.id, {
        reset_traffic: true,
        status: user.status === "limited" ? "active" : user.status
      });
      setNotice(`Счётчик трафика «${user.username}» сброшен.`);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось сбросить трафик");
    }
  }

  async function handleToggleStatus(user: UserDTO) {
    setError(null);
    const nextStatus: UserStatus = user.status === "disabled" ? "active" : "disabled";
    try {
      await api.updateUser(user.id, { status: nextStatus });
      setNotice(
        `Пользователь «${user.username}» ${nextStatus === "active" ? "включён" : "отключён"}.`
      );
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось изменить статус");
    }
  }

  async function handleRotateToken(user: UserDTO) {
    setError(null);
    try {
      await api.rotateUserToken(user.id);
      setNotice(`sub_token для «${user.username}» перевыпущен.`);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось перевыпустить токен");
    }
  }

  async function handleDeleteUser(user: UserDTO) {
    setError(null);
    try {
      await api.deleteUser(user.id);
      setNotice(`Пользователь «${user.username}» удалён.`);
      await loadUsers();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось удалить пользователя");
    }
  }

  async function handleOpenSubscription(user: UserDTO) {
    setSubModalUser(user);
    setSubData(null);
    setSubTab("vless");
    setSubLoading(true);
    setError(null);
    try {
      const res = await api.getUserSubscription(user.id);
      setSubData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось загрузить подписку");
    } finally {
      setSubLoading(false);
    }
  }

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    setNotice(ok ? `${label} скопировано.` : "Не удалось скопировать в буфер обмена.");
  }

  const activeFormatUrl = subData ? subData.formats[subTab] : "";
  const safeSubHref = toSafeHttpUrl(subData?.sub_url);
  const safeFormatHref = toSafeHttpUrl(activeFormatUrl);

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

      <section className="wg-card" aria-label="Пользователи и подписки">
        <div className="wg-card-header">
          <div>
            <h2 className="wg-card-title">Пользователи и подписки</h2>
            <p className="wg-card-subtitle">
              Всего показано: {filteredUsers.length} из {users.length}
            </p>
          </div>
          <div className="wg-btn-group">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              disabled={loading}
              onClick={() => void loadUsers()}
            >
              <RefreshIcon size={14} />
              Обновить
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-primary wg-btn-sm"
              onClick={openCreateModal}
            >
              <PlusIcon size={14} />
              Создать пользователя
            </button>
          </div>
        </div>

        <div className="wg-filters" style={{ marginBottom: 14 }}>
          <input
            aria-label="Поиск пользователей"
            className="wg-input"
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Поиск по логину, заметке, UUID…"
          />
          <select
            aria-label="Фильтр статуса пользователей"
            className="wg-select"
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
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
            value={slotFilter}
            onChange={(e) => setSlotFilter(e.target.value)}
          >
            <option value="all">Все слоты</option>
            {availableSlots.map((slot) => (
              <option key={slot} value={String(slot)}>
                {slot === 0 ? "Slot 0 (Direct)" : `Slot ${slot}`}
              </option>
            ))}
          </select>
        </div>

        {filteredUsers.length === 0 ? (
          <div className="wg-empty">Подходящие пользователи не найдены.</div>
        ) : (
          <div className="wg-table-wrap">
            <table className="wg-table">
              <thead>
                <tr>
                  <th>Пользователь</th>
                  <th>Статус</th>
                  <th>Трафик</th>
                  <th>Срок действия</th>
                  <th>Выход / Direct</th>
                  <th>Действия</th>
                </tr>
              </thead>
              <tbody>
                {filteredUsers.map((user) => {
                  const pct = calcUsagePercent(
                    user.traffic_used_bytes,
                    user.traffic_limit_bytes
                  );
                  return (
                    <tr key={user.id}>
                      <td>
                        <strong>{user.username}</strong>
                        {user.note ? (
                          <div className="wg-small wg-muted">{user.note}</div>
                        ) : null}
                      </td>
                      <td>
                        <span className={`wg-badge ${statusBadgeClass(user.status)}`}>
                          {user.status}
                        </span>
                      </td>
                      <td style={{ minWidth: 165 }}>
                        <div className="wg-small wg-mono">
                          {formatBytes(user.traffic_used_bytes)} /{" "}
                          {user.traffic_limit_bytes > 0
                            ? formatBytes(user.traffic_limit_bytes)
                            : "∞"}
                        </div>
                        {user.traffic_limit_bytes > 0 ? (
                          <div className="wg-progress" style={{ marginTop: 4 }}>
                            <div
                              className={`wg-progress-bar ${
                                pct >= 95 ? "is-danger" : pct >= 80 ? "is-warn" : ""
                              }`}
                              style={{ width: `${pct}%` }}
                            />
                          </div>
                        ) : null}
                        <div className="wg-small wg-muted">
                          сброс: {user.traffic_reset_strategy}
                        </div>
                      </td>
                      <td className="wg-small">
                        {user.expire_at ? formatDateTime(user.expire_at) : "Бессрочно"}
                      </td>
                      <td>
                        <div className="wg-kv">
                          <span className="wg-badge wg-badge-info">
                            {user.assigned_slot === 0
                              ? "Slot 0 (Direct)"
                              : `Slot ${user.assigned_slot}`}
                          </span>
                          <span
                            className={`wg-badge ${
                              user.allow_direct ? "wg-badge-ok" : ""
                            }`}
                          >
                            {user.allow_direct ? "Direct OK" : "Relay only"}
                          </span>
                        </div>
                      </td>
                      <td>
                        <div className="wg-btn-group">
                          <button
                            type="button"
                            className="wg-btn wg-btn-info wg-btn-sm"
                            onClick={() => void handleOpenSubscription(user)}
                          >
                            <QrIcon size={14} />
                            Подписка
                          </button>
                          {user.sub_url ? (
                            <button
                              type="button"
                              className="wg-btn wg-btn-sm"
                              onClick={() =>
                                void handleCopy(user.sub_url, `URL ${user.username}`)
                              }
                            >
                              <CopyIcon size={14} />
                              URL
                            </button>
                          ) : null}
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => void handleExtend30d(user)}
                          >
                            +30д
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => openEditModal(user)}
                          >
                            Изм.
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => void handleResetTraffic(user)}
                          >
                            Сброс
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => void handleToggleStatus(user)}
                          >
                            {user.status === "disabled" ? "Вкл" : "Выкл"}
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-sm"
                            onClick={() => void handleRotateToken(user)}
                          >
                            Токен
                          </button>
                          <button
                            type="button"
                            className="wg-btn wg-btn-danger wg-btn-sm"
                            onClick={() => void handleDeleteUser(user)}
                          >
                            Удалить
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Create / Edit User Modal */}
      <Modal
        open={formOpen}
        title={formState.id === null ? "Новый пользователь" : "Редактировать пользователя"}
        onClose={() => setFormOpen(false)}
      >
        <form className="wg-form" onSubmit={handleSubmitUser}>
          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-user-name">Имя пользователя</label>
              <input
                id="wg-user-name"
                className="wg-input"
                required
                value={formState.username}
                onChange={(e) => setFormState({ ...formState, username: e.target.value })}
                placeholder="alice"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-user-status">Статус</label>
              <select
                id="wg-user-status"
                className="wg-select"
                value={formState.status}
                onChange={(e) =>
                  setFormState({ ...formState, status: e.target.value as UserStatus })
                }
              >
                <option value="active">active</option>
                <option value="disabled">disabled</option>
                <option value="expired">expired</option>
                <option value="limited">limited</option>
              </select>
            </div>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-user-limit">Лимит трафика (GiB, 0 = безлимит)</label>
              <input
                id="wg-user-limit"
                className="wg-input"
                type="number"
                min={0}
                step="any"
                value={formState.trafficLimitGiB}
                onChange={(e) =>
                  setFormState({ ...formState, trafficLimitGiB: e.target.value })
                }
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-user-reset">Сброс трафика</label>
              <select
                id="wg-user-reset"
                className="wg-select"
                value={formState.trafficResetStrategy}
                onChange={(e) =>
                  setFormState({
                    ...formState,
                    trafficResetStrategy: e.target.value as TrafficResetStrategy
                  })
                }
              >
                <option value="none">none</option>
                <option value="day">day</option>
                <option value="week">week</option>
                <option value="month">month</option>
              </select>
            </div>
          </div>

          <div className="wg-form-row">
            <div className="wg-field">
              <label htmlFor="wg-user-expire">Истекает (UTC, пусто = бессрочно)</label>
              <input
                id="wg-user-expire"
                className="wg-input"
                type="datetime-local"
                value={formState.expireAt}
                onChange={(e) => setFormState({ ...formState, expireAt: e.target.value })}
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-user-slot">Назначенный egress-слот</label>
              <input
                id="wg-user-slot"
                className="wg-input"
                type="number"
                min={0}
                value={formState.assignedSlot}
                onChange={(e) => setFormState({ ...formState, assignedSlot: e.target.value })}
              />
            </div>
          </div>

          <label className="wg-checkbox">
            <input
              type="checkbox"
              checked={formState.allowDirect}
              onChange={(e) =>
                setFormState({ ...formState, allowDirect: e.target.checked })
              }
            />
            Разрешить прямой доступ к Exit (`allow_direct`)
          </label>

          <div className="wg-field">
            <label htmlFor="wg-user-note">Заметка</label>
            <input
              id="wg-user-note"
              className="wg-input"
              value={formState.note}
              onChange={(e) => setFormState({ ...formState, note: e.target.value })}
              placeholder="Опциональное описание"
            />
          </div>

          <div className="wg-modal-footer">
            <button
              type="button"
              className="wg-btn"
              onClick={() => setFormOpen(false)}
            >
              Отмена
            </button>
            <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
              {saving ? "Сохранение…" : "Сохранить"}
            </button>
          </div>
        </form>
      </Modal>

      {/* Subscription Modal */}
      <Modal
        open={subModalUser !== null}
        title={subModalUser ? `Подписка: ${subModalUser.username}` : "Подписка"}
        onClose={() => {
          setSubModalUser(null);
          setSubData(null);
        }}
      >
        {subLoading ? (
          <div className="wg-empty">Загрузка подписки…</div>
        ) : subData ? (
          <div className="wg-form">
            <div className="wg-field">
              <label>Единая ссылка подписки</label>
              <div className="wg-btn-group">
                <input
                  className="wg-input wg-mono"
                  readOnly
                  value={subData.sub_url}
                />
                <button
                  type="button"
                  className="wg-btn wg-btn-primary wg-btn-sm"
                  onClick={() => void handleCopy(subData.sub_url, "Ссылка подписки")}
                >
                  <CopyIcon size={14} />
                  Копировать
                </button>
                {safeSubHref ? (
                  <a
                    className="wg-btn wg-btn-sm"
                    href={safeSubHref}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Открыть
                  </a>
                ) : null}
              </div>
            </div>

            <SafeQrImage
              qrSvg={subData.qr_svg}
              alt={`QR подписки ${subModalUser?.username ?? ""}`}
            />

            <div className="wg-field">
              <label>Форматы клиентов</label>
              <div className="wg-segmented" role="tablist" aria-label="Форматы подписки">
                {(["vless", "singbox", "clash", "html"] as SubFormatKey[]).map((fmt) => (
                  <button
                    key={fmt}
                    type="button"
                    role="tab"
                    aria-selected={subTab === fmt}
                    className={subTab === fmt ? "is-active" : ""}
                    onClick={() => setSubTab(fmt)}
                  >
                    {fmt}
                  </button>
                ))}
              </div>
              <div className="wg-btn-group" style={{ marginTop: 8 }}>
                <input
                  className="wg-input wg-mono"
                  readOnly
                  value={activeFormatUrl}
                />
                <button
                  type="button"
                  className="wg-btn wg-btn-sm"
                  onClick={() =>
                    void handleCopy(activeFormatUrl, `Ссылка (${subTab})`)
                  }
                >
                  <CopyIcon size={14} />
                  Копировать
                </button>
                {safeFormatHref ? (
                  <a
                    className="wg-btn wg-btn-sm"
                    href={safeFormatHref}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Открыть
                  </a>
                ) : null}
              </div>
            </div>
          </div>
        ) : (
          <div className="wg-empty">Нет данных подписки.</div>
        )}
      </Modal>
    </>
  );
}
