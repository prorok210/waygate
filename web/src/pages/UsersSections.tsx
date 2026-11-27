import { Fragment } from "react";
import type { SlotDTO, SubscriptionDTO, UserDTO } from "../api/types";
import { DropdownMenu, type DropdownMenuItem } from "../components/DropdownMenu";
import {
  ChevronDownIcon,
  ChevronRightIcon,
  CopyIcon,
  EditIcon,
  PlusIcon,
  QrIcon
} from "../components/Icons";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { calcUsagePercent, formatBytes, formatDateTime } from "../utils/format";
import {
  resolveEgressRouteLabel,
  statusBadgeClass,
  userStatusBadgeClass
} from "./usersHelpers";

export interface SubscriptionRowHandlers {
  onOpenLinks: (sub: SubscriptionDTO) => void;
  onCopyUrl: (url: string, label: string) => void;
  onEditSub: (sub: SubscriptionDTO) => void;
  onExtend30d: (sub: SubscriptionDTO) => void;
  onResetTraffic: (sub: SubscriptionDTO) => void;
  onToggleSubStatus: (sub: SubscriptionDTO) => void;
  onRotateToken: (sub: SubscriptionDTO) => void;
  onDeleteSub: (sub: SubscriptionDTO) => void;
}

export interface UserRowHandlers {
  onAddSubForUser: (user: UserDTO) => void;
  onEditUser: (user: UserDTO) => void;
  onToggleUserStatus: (user: UserDTO) => void;
  onDeleteUser: (user: UserDTO) => void;
}

export function UsersFilterBar(props: {
  search: string;
  statusFilter: string;
  slotFilter: string;
  availableSlots: number[];
  slots: SlotDTO[];
  onSearchChange: (val: string) => void;
  onStatusChange: (val: string) => void;
  onSlotChange: (val: string) => void;
}) {
  const { t } = useI18n();
  return (
    <div className="wg-filters" style={{ marginBottom: 14 }}>
      <input
        aria-label={t("users.searchAria")}
        className="wg-input"
        type="search"
        value={props.search}
        onChange={(e) => props.onSearchChange(e.target.value)}
        placeholder={t("users.searchPlaceholder")}
      />
      <Select
        ariaLabel={t("users.filterStatusAria")}
        autoWidth
        value={props.statusFilter}
        options={[
          { value: "all", label: t("users.allStatuses") },
          { value: "active", label: t("users.status_active") },
          { value: "disabled", label: t("users.status_disabled") },
          { value: "expired", label: t("users.status_expired") },
          { value: "limited", label: t("users.status_limited") }
        ]}
        onChange={props.onStatusChange}
      />
      <Select
        ariaLabel={t("users.filterEgressAria")}
        autoWidth
        value={props.slotFilter}
        options={[
          { value: "all", label: t("users.allRoutes") },
          ...props.availableSlots.map((slotNum) => ({
            value: String(slotNum),
            label: resolveEgressRouteLabel(slotNum, props.slots, t)
          }))
        ]}
        onChange={props.onSlotChange}
      />
    </div>
  );
}

function SubscriptionRow({
  sub,
  slots,
  showOwner,
  handlers
}: {
  sub: SubscriptionDTO;
  slots: SlotDTO[];
  showOwner: boolean;
  handlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  const pct = calcUsagePercent(sub.traffic_used_bytes, sub.traffic_limit_bytes);
  const routeLabel = resolveEgressRouteLabel(sub.assigned_slot, slots, t);
  const cadenceLabel = t(`users.cadence_${sub.traffic_reset_strategy}`);

  const menuItems: DropdownMenuItem[] = [
    { id: "edit", label: t("users.actionEdit"), onSelect: () => handlers.onEditSub(sub) },
    {
      id: "extend",
      label: t("users.actionExtend30d"),
      onSelect: () => handlers.onExtend30d(sub)
    },
    {
      id: "reset",
      label: t("users.actionResetTraffic"),
      onSelect: () => handlers.onResetTraffic(sub)
    },
    {
      id: "toggle",
      label: sub.status === "disabled" ? t("common.enable") : t("common.disable"),
      onSelect: () => handlers.onToggleSubStatus(sub)
    },
    {
      id: "rotate",
      label: t("users.actionRotateToken"),
      onSelect: () => handlers.onRotateToken(sub)
    },
    {
      id: "delete",
      label: t("users.actionDelete"),
      danger: true,
      dividerBefore: true,
      onSelect: () => handlers.onDeleteSub(sub)
    }
  ];

  return (
    <tr>
      <td>
        <div className="wg-kv">
          <strong>{sub.name}</strong>
          {showOwner ? (
            <span className="wg-small wg-muted">
              {sub.user_display_name
                ? `${sub.user_display_name} (@${sub.username})`
                : `@${sub.username}`}
            </span>
          ) : null}
        </div>
        {sub.note ? <div className="wg-small wg-muted">{sub.note}</div> : null}
      </td>
      <td>
        <span className={`wg-badge ${statusBadgeClass(sub.status)}`}>
          {t(`users.status_${sub.status}`)}
        </span>
      </td>
      <td style={{ minWidth: 132 }}>
        <div className="wg-small wg-mono">
          {formatBytes(sub.traffic_used_bytes)} /{" "}
          {sub.traffic_limit_bytes > 0 ? formatBytes(sub.traffic_limit_bytes) : "∞"}
        </div>
        {sub.traffic_limit_bytes > 0 ? (
          <div className="wg-progress" style={{ marginTop: 4 }}>
            <div
              className={`wg-progress-bar ${pct >= 95 ? "is-danger" : pct >= 80 ? "is-warn" : ""}`}
              style={{ width: `${pct}%` }}
            />
          </div>
        ) : null}
        <div className="wg-small wg-muted">
          {t("users.resetCadence", { cadence: cadenceLabel })}
        </div>
      </td>
      <td className="wg-small">
        {sub.expire_at ? formatDateTime(sub.expire_at) : t("users.noExpiry")}
      </td>
      <td>
        <div className="wg-kv">
          <span className="wg-badge wg-badge-info">{routeLabel}</span>
          {sub.chains.map((chain) => (
            <span key={chain.chain_id} className="wg-badge">
              {chain.chain_label || chain.chain_name}
            </span>
          ))}
        </div>
      </td>
      <td>
        <span className={`wg-badge ${sub.allow_direct ? "wg-badge-ok" : ""}`}>
          {sub.allow_direct ? t("users.directExitAllowed") : t("users.directExitRelayOnly")}
        </span>
      </td>
      <td className="wg-col-actions">
        <div className="wg-row-actions">
          <button
            type="button"
            className="wg-btn wg-btn-info wg-btn-sm"
            onClick={() => handlers.onOpenLinks(sub)}
          >
            <QrIcon size={14} />
            {t("users.actionQrLinks")}
          </button>
          {sub.sub_url ? (
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => handlers.onCopyUrl(sub.sub_url, `${sub.username} · ${sub.name}`)}
            >
              <CopyIcon size={14} />
              {t("users.actionCopyUrl")}
            </button>
          ) : null}
          <button
            type="button"
            className="wg-btn wg-btn-sm wg-btn-icon"
            aria-label={`${t("users.actionEdit")} (${sub.name})`}
            title={t("users.actionEdit")}
            onClick={() => handlers.onEditSub(sub)}
          >
            <EditIcon size={14} />
          </button>
          <DropdownMenu
            items={menuItems}
            ariaLabel={`${t("common.moreActions")} (${sub.name})`}
          />
        </div>
      </td>
    </tr>
  );
}

export function AllSubscriptionsTable({
  subscriptions,
  slots,
  handlers
}: {
  subscriptions: SubscriptionDTO[];
  slots: SlotDTO[];
  handlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  if (subscriptions.length === 0) {
    return <div className="wg-empty">{t("users.noSubscriptions")}</div>;
  }
  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>{t("users.colDevice")}</th>
            <th>{t("users.colStatus")}</th>
            <th>{t("users.colTraffic")}</th>
            <th>{t("users.colExpires")}</th>
            <th>{t("users.colEgressRoute")}</th>
            <th>{t("users.colDirectExit")}</th>
            <th className="wg-col-actions-head">{t("users.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {subscriptions.map((sub) => (
            <SubscriptionRow
              key={sub.id}
              sub={sub}
              slots={slots}
              showOwner={true}
              handlers={handlers}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}

function UserNestedSubscriptionsRow({
  userSubs,
  slots,
  subHandlers
}: {
  userSubs: SubscriptionDTO[];
  slots: SlotDTO[];
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  return (
    <tr className="wg-nested-row">
      <td colSpan={5}>
        <div className="wg-nested-wrap">
          {userSubs.length === 0 ? (
            <div className="wg-empty" style={{ padding: "12px 8px" }}>
              {t("users.noUserSubscriptions")}
            </div>
          ) : (
            <div className="wg-table-wrap">
              <table className="wg-table wg-table-nested">
                <thead>
                  <tr>
                    <th>{t("users.colDevice")}</th>
                    <th>{t("users.colStatus")}</th>
                    <th>{t("users.colTraffic")}</th>
                    <th>{t("users.colExpires")}</th>
                    <th>{t("users.colEgressRoute")}</th>
                    <th>{t("users.colDirectExit")}</th>
                    <th className="wg-col-actions-head">{t("users.colActions")}</th>
                  </tr>
                </thead>
                <tbody>
                  {userSubs.map((sub) => (
                    <SubscriptionRow
                      key={sub.id}
                      sub={sub}
                      slots={slots}
                      showOwner={false}
                      handlers={subHandlers}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </td>
    </tr>
  );
}

function UserRowWithDevices({
  user,
  userSubs,
  expanded,
  slots,
  onToggleExpand,
  userHandlers,
  subHandlers
}: {
  user: UserDTO;
  userSubs: SubscriptionDTO[];
  expanded: boolean;
  slots: SlotDTO[];
  onToggleExpand: (userId: number) => void;
  userHandlers: UserRowHandlers;
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  const pct = calcUsagePercent(user.total_traffic_used_bytes, user.total_traffic_limit_bytes);
  const userMenuItems: DropdownMenuItem[] = [
    {
      id: "edit-user",
      label: t("users.actionEditUser"),
      onSelect: () => userHandlers.onEditUser(user)
    },
    {
      id: "toggle-user",
      label: user.status === "disabled" ? t("common.enable") : t("common.disable"),
      onSelect: () => userHandlers.onToggleUserStatus(user)
    },
    {
      id: "delete-user",
      label: t("users.actionDelete"),
      danger: true,
      dividerBefore: true,
      onSelect: () => userHandlers.onDeleteUser(user)
    }
  ];

  return (
    <Fragment>
      <tr>
        <td>
          <div className="wg-kv">
            <button
              type="button"
              className="wg-btn wg-btn-sm wg-btn-icon"
              aria-expanded={expanded}
              aria-label={
                expanded
                  ? `${t("users.collapseSubscriptions")} (${user.username})`
                  : `${t("users.expandSubscriptions")} (${user.username})`
              }
              onClick={() => onToggleExpand(user.id)}
            >
              {expanded ? <ChevronDownIcon size={14} /> : <ChevronRightIcon size={14} />}
            </button>
            <div>
              <strong>{user.display_name || user.username}</strong>
              <div className="wg-small wg-muted">
                @{user.username}
                {user.telegram_id ? ` · TG: ${user.telegram_id}` : ""}
              </div>
              {user.note ? <div className="wg-small wg-muted">{user.note}</div> : null}
            </div>
          </div>
        </td>
        <td>
          <span className={`wg-badge ${userStatusBadgeClass(user.status)}`}>
            {user.status === "active" ? t("users.status_active") : t("users.status_disabled")}
          </span>
        </td>
        <td>
          <button
            type="button"
            className="wg-badge wg-badge-info wg-badge-btn"
            onClick={() => onToggleExpand(user.id)}
          >
            {t("users.subsCountPill", {
              active: user.active_subscriptions_count,
              total: user.subscriptions_count
            })}
          </button>
        </td>
        <td style={{ minWidth: 132 }}>
          <div className="wg-small wg-mono">
            {formatBytes(user.total_traffic_used_bytes)} /{" "}
            {user.total_traffic_limit_bytes > 0
              ? formatBytes(user.total_traffic_limit_bytes)
              : "∞"}
          </div>
          {user.total_traffic_limit_bytes > 0 ? (
            <div className="wg-progress" style={{ marginTop: 4 }}>
              <div
                className={`wg-progress-bar ${pct >= 95 ? "is-danger" : pct >= 80 ? "is-warn" : ""}`}
                style={{ width: `${pct}%` }}
              />
            </div>
          ) : null}
        </td>
        <td className="wg-col-actions">
          <div className="wg-row-actions">
            <button
              type="button"
              className="wg-btn wg-btn-sm"
              onClick={() => userHandlers.onAddSubForUser(user)}
            >
              <PlusIcon size={13} />
              {t("users.addSubscriptionShort")}
            </button>
            <button
              type="button"
              className="wg-btn wg-btn-sm wg-btn-icon"
              aria-label={`${t("users.actionEditUser")} (${user.username})`}
              title={t("users.actionEditUser")}
              onClick={() => userHandlers.onEditUser(user)}
            >
              <EditIcon size={14} />
            </button>
            <DropdownMenu
              items={userMenuItems}
              ariaLabel={`${t("common.moreActions")} (${user.username})`}
            />
          </div>
        </td>
      </tr>

      {expanded ? (
        <UserNestedSubscriptionsRow
          userSubs={userSubs}
          slots={slots}
          subHandlers={subHandlers}
        />
      ) : null}
    </Fragment>
  );
}

export function UsersByUserTable({
  users,
  subsByUserId,
  expandedUserIds,
  slots,
  onToggleExpand,
  userHandlers,
  subHandlers
}: {
  users: UserDTO[];
  subsByUserId: Map<number, SubscriptionDTO[]>;
  expandedUserIds: Set<number>;
  slots: SlotDTO[];
  onToggleExpand: (userId: number) => void;
  userHandlers: UserRowHandlers;
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  if (users.length === 0) {
    return <div className="wg-empty">{t("users.noUsers")}</div>;
  }

  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>{t("users.colUser")}</th>
            <th>{t("users.colStatus")}</th>
            <th>{t("users.colSubscriptions")}</th>
            <th>{t("users.colTraffic")}</th>
            <th className="wg-col-actions-head">{t("users.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <UserRowWithDevices
              key={user.id}
              user={user}
              userSubs={subsByUserId.get(user.id) ?? []}
              expanded={expandedUserIds.has(user.id)}
              slots={slots}
              onToggleExpand={onToggleExpand}
              userHandlers={userHandlers}
              subHandlers={subHandlers}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}
