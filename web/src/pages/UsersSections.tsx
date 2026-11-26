import type { FormEvent } from "react";
import type {
  SubscriptionDTO,
  SubscriptionStatus,
  TrafficResetStrategy,
  UserSubscriptionDTO
} from "../api/types";
import { CopyIcon, QrIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { SafeQrImage } from "../components/SafeQrImage";
import { calcUsagePercent, formatBytes, formatDateTime, toSafeHttpUrl } from "../utils/format";
import { statusBadgeClass, type SubFormatKey, type UserFormState } from "./usersHelpers";

interface UsersTableProps {
  users: SubscriptionDTO[];
  onOpenSubscription: (user: SubscriptionDTO) => void;
  onCopyUrl: (url: string, label: string) => void;
  onExtend30d: (user: SubscriptionDTO) => void;
  onEdit: (user: SubscriptionDTO) => void;
  onResetTraffic: (user: SubscriptionDTO) => void;
  onToggleStatus: (user: SubscriptionDTO) => void;
  onRotateToken: (user: SubscriptionDTO) => void;
  onDelete: (user: SubscriptionDTO) => void;
}

function UserRow({
  user,
  onOpenSubscription,
  onCopyUrl,
  onExtend30d,
  onEdit,
  onResetTraffic,
  onToggleStatus,
  onRotateToken,
  onDelete
}: Omit<UsersTableProps, "users"> & { user: SubscriptionDTO }) {
  const pct = calcUsagePercent(user.traffic_used_bytes, user.traffic_limit_bytes);

  return (
    <tr>
      <td>
        <strong>{user.username}</strong>
        {user.note ? <div className="wg-small wg-muted">{user.note}</div> : null}
      </td>
      <td>
        <span className={`wg-badge ${statusBadgeClass(user.status)}`}>{user.status}</span>
      </td>
      <td style={{ minWidth: 165 }}>
        <div className="wg-small wg-mono">
          {formatBytes(user.traffic_used_bytes)} /{" "}
          {user.traffic_limit_bytes > 0 ? formatBytes(user.traffic_limit_bytes) : "∞"}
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
        <div className="wg-small wg-muted">сброс: {user.traffic_reset_strategy}</div>
      </td>
      <td className="wg-small">
        {user.expire_at ? formatDateTime(user.expire_at) : "Бессрочно"}
      </td>
      <td>
        <div className="wg-kv">
          <span className="wg-badge wg-badge-info">
            {user.assigned_slot === 0 ? "Slot 0 (Direct)" : `Slot ${user.assigned_slot}`}
          </span>
          <span className={`wg-badge ${user.allow_direct ? "wg-badge-ok" : ""}`}>
            {user.allow_direct ? "Direct OK" : "Relay only"}
          </span>
        </div>
      </td>
      <td>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-info wg-btn-sm"
            onClick={() => onOpenSubscription(user)}
          >
            <QrIcon size={14} />
            Подписка
          </button>
          {user.sub_url ? (
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => onCopyUrl(user.sub_url, `URL ${user.username}`)}
            >
              <CopyIcon size={14} />
              URL
            </button>
          ) : null}
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => onExtend30d(user)}>
            +30д
          </button>
          <button type="button" className="wg-btn wg-btn-sm" onClick={() => onEdit(user)}>
            Изм.
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onResetTraffic(user)}
          >
            Сброс
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onToggleStatus(user)}
          >
            {user.status === "disabled" ? "Вкл" : "Выкл"}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onRotateToken(user)}
          >
            Токен
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            onClick={() => onDelete(user)}
          >
            Удалить
          </button>
        </div>
      </td>
    </tr>
  );
}

export function UsersTable({ users, ...handlers }: UsersTableProps) {
  if (users.length === 0) {
    return <div className="wg-empty">Подходящие пользователи не найдены.</div>;
  }

  return (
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
          {users.map((user) => (
            <UserRow key={user.id} user={user} {...handlers} />
          ))}
        </tbody>
      </table>
    </div>
  );
}

interface UserFormModalProps {
  open: boolean;
  formState: UserFormState;
  saving: boolean;
  onChange: (next: UserFormState) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}

export function UserFormModal({
  open,
  formState,
  saving,
  onChange,
  onClose,
  onSubmit
}: UserFormModalProps) {
  return (
    <Modal
      open={open}
      title={formState.id === null ? "Новый пользователь" : "Редактировать пользователя"}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-user-name">Имя пользователя</label>
            <input
              id="wg-user-name"
              className="wg-input"
              required
              value={formState.username}
              onChange={(e) => onChange({ ...formState, username: e.target.value })}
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
                onChange({ ...formState, status: e.target.value as SubscriptionStatus })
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
              onChange={(e) => onChange({ ...formState, trafficLimitGiB: e.target.value })}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-user-reset">Сброс трафика</label>
            <select
              id="wg-user-reset"
              className="wg-select"
              value={formState.trafficResetStrategy}
              onChange={(e) =>
                onChange({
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
              onChange={(e) => onChange({ ...formState, expireAt: e.target.value })}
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
              onChange={(e) => onChange({ ...formState, assignedSlot: e.target.value })}
            />
          </div>
        </div>

        <label className="wg-checkbox">
          <input
            type="checkbox"
            checked={formState.allowDirect}
            onChange={(e) => onChange({ ...formState, allowDirect: e.target.checked })}
          />
          Разрешить прямой доступ к Exit (`allow_direct`)
        </label>

        <div className="wg-field">
          <label htmlFor="wg-user-note">Заметка</label>
          <input
            id="wg-user-note"
            className="wg-input"
            value={formState.note}
            onChange={(e) => onChange({ ...formState, note: e.target.value })}
            placeholder="Опциональное описание"
          />
        </div>

        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            Отмена
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={saving}>
            {saving ? "Сохранение…" : "Сохранить"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

interface SubscriptionModalProps {
  user: SubscriptionDTO | null;
  subData: UserSubscriptionDTO | null;
  loading: boolean;
  subTab: SubFormatKey;
  onTabChange: (tab: SubFormatKey) => void;
  onCopy: (text: string, label: string) => void;
  onClose: () => void;
}

export function SubscriptionModal({
  user,
  subData,
  loading,
  subTab,
  onTabChange,
  onCopy,
  onClose
}: SubscriptionModalProps) {
  const activeFormatUrl = subData ? subData.formats[subTab] : "";
  const safeSubHref = toSafeHttpUrl(subData?.sub_url);
  const safeFormatHref = toSafeHttpUrl(activeFormatUrl);

  return (
    <Modal
      open={user !== null}
      title={user ? `Подписка: ${user.username}` : "Подписка"}
      onClose={onClose}
    >
      {loading ? (
        <div className="wg-empty">Загрузка подписки…</div>
      ) : subData ? (
        <div className="wg-form">
          <div className="wg-field">
            <label>Единая ссылка подписки</label>
            <div className="wg-btn-group">
              <input className="wg-input wg-mono" readOnly value={subData.sub_url} />
              <button
                type="button"
                className="wg-btn wg-btn-primary wg-btn-sm"
                onClick={() => onCopy(subData.sub_url, "Ссылка подписки")}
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

          <SafeQrImage qrSvg={subData.qr_svg} alt={`QR подписки ${user?.username ?? ""}`} />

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
                  onClick={() => onTabChange(fmt)}
                >
                  {fmt}
                </button>
              ))}
            </div>
            <div className="wg-btn-group" style={{ marginTop: 8 }}>
              <input className="wg-input wg-mono" readOnly value={activeFormatUrl} />
              <button
                type="button"
                className="wg-btn wg-btn-sm"
                onClick={() => onCopy(activeFormatUrl, `Ссылка (${subTab})`)}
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
  );
}
