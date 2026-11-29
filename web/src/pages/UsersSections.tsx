import { Fragment, type MouseEvent } from "react";
import type { SubscriptionDTO, UserDTO } from "../api/types";
import { DropdownMenu, type DropdownMenuItem } from "../components/DropdownMenu";
import {
  ChevronDownIcon,
  ChevronRightIcon,
  CopyIcon,
  EditIcon,
  PlusIcon,
  QrIcon,
  SearchIcon
} from "../components/Icons";
import { Select } from "../components/Select";
import { useI18n } from "../i18n";
import { calcUsagePercent, formatBytes, formatDateTime } from "../utils/format";
import {
  getUserInitials,
  statusBadgeClass,
  usersLabel,
  userStatusBadgeClass
} from "./usersHelpers";

export interface SubscriptionRowHandlers {
  onOpenLinks: (sub: SubscriptionDTO) => void;
  onCopyUrl: (url: string, label: string) => void;
  onEditSub: (sub: SubscriptionDTO) => void;
  onExtendSub: (sub: SubscriptionDTO) => void;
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

export function ConnectedIpBadge({ ip }: { ip?: string | null }) {
  const { lang } = useI18n();
  const cleanIp = ip?.trim() ?? "";
  if (cleanIp) {
    return (
      <span className="wg-conn-ip is-online" title={usersLabel(lang, "statusOnline")}>
        <span className="wg-conn-ip-dot" aria-hidden="true" />
        <span>{cleanIp}</span>
      </span>
    );
  }
  return (
    <span className="wg-conn-ip is-offline">
      <span className="wg-conn-ip-dot" aria-hidden="true" />
      <span>{usersLabel(lang, "statusOffline")}</span>
    </span>
  );
}

export function UsersKpiStrip({
  users,
  subscriptions
}: {
  users: UserDTO[];
  subscriptions: SubscriptionDTO[];
}) {
  const { lang } = useI18n();
  const activeUsers = users.filter((u) => u.status === "active").length;
  const activeSubs = subscriptions.filter(
    (s) => s.status === "active" && s.user_status === "active"
  ).length;
  const onlineSubs = subscriptions.filter((s) => Boolean(s.connected_ip?.trim())).length;
  const totalTraffic = subscriptions.reduce(
    (acc, s) => acc + Math.max(0, s.traffic_used_bytes),
    0
  );

  return (
    <div className="wg-users-kpi-strip">
      <div className="wg-users-kpi">
        <span className="wg-users-kpi-label">
          <span className="wg-users-kpi-dot" aria-hidden="true" />
          {usersLabel(lang, "kpiTotalUsers")}
        </span>
        <span className="wg-users-kpi-value">{users.length}</span>
        <span className="wg-users-kpi-meta">
          {usersLabel(lang, "kpiUsersActiveMeta", { active: activeUsers })}
        </span>
      </div>
      <div className="wg-users-kpi">
        <span className="wg-users-kpi-label">
          <span className="wg-users-kpi-dot is-info" aria-hidden="true" />
          {usersLabel(lang, "kpiActiveSubs")}
        </span>
        <span className="wg-users-kpi-value">{activeSubs}</span>
        <span className="wg-users-kpi-meta">
          {usersLabel(lang, "kpiSubsTotalMeta", { total: subscriptions.length })}
        </span>
      </div>
      <div className="wg-users-kpi">
        <span className="wg-users-kpi-label">
          <span className="wg-users-kpi-dot is-healthy" aria-hidden="true" />
          {usersLabel(lang, "kpiOnlineNow")}
        </span>
        <span className="wg-users-kpi-value">{onlineSubs}</span>
        <span className="wg-users-kpi-meta">{usersLabel(lang, "kpiOnlineSubMeta")}</span>
      </div>
      <div className="wg-users-kpi">
        <span className="wg-users-kpi-label">
          <span className="wg-users-kpi-dot is-purple" aria-hidden="true" />
          {usersLabel(lang, "kpiTotalTraffic")}
        </span>
        <span className="wg-users-kpi-value wg-mono">{formatBytes(totalTraffic)}</span>
        <span className="wg-users-kpi-meta">{usersLabel(lang, "kpiTrafficMeta")}</span>
      </div>
    </div>
  );
}

export function UsersFilterBar(props: {
  search: string;
  statusFilter: string;
  onSearchChange: (val: string) => void;
  onStatusChange: (val: string) => void;
}) {
  const { t, lang } = useI18n();
  return (
    <div className="wg-users-toolbar">
      <div className="wg-users-search-wrap">
        <span className="wg-users-search-icon" aria-hidden="true">
          <SearchIcon size={14} />
        </span>
        <input
          aria-label={t("users.searchAria")}
          className="wg-input"
          type="search"
          value={props.search}
          onChange={(e) => props.onSearchChange(e.target.value)}
          placeholder={usersLabel(lang, "searchPlaceholder")}
        />
      </div>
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
    </div>
  );
}

function SubscriptionExpiryCell({ expireAt }: { expireAt: string | null }) {
  const { t } = useI18n();
  return (
    <td className="wg-small wg-mono">
      {expireAt ? (
        formatDateTime(expireAt)
      ) : (
        <span
          className="wg-badge wg-expiry-never"
          title={t("users.noExpiryTooltip")}
          aria-label={t("users.noExpiryTooltip")}
        >
          ∞
        </span>
      )}
    </td>
  );
}

function SubscriptionTrafficCell({
  usedBytes,
  limitBytes,
  cadenceLabel
}: {
  usedBytes: number;
  limitBytes: number;
  cadenceLabel?: string;
}) {
  const { t } = useI18n();
  const pct = calcUsagePercent(usedBytes, limitBytes);
  return (
    <td>
      <div className="wg-users-traffic">
        <div className="wg-users-traffic-text">
          {formatBytes(usedBytes)} / {limitBytes > 0 ? formatBytes(limitBytes) : "∞"}
        </div>
        {limitBytes > 0 ? (
          <div className="wg-users-traffic-bar">
            <div
              className={`wg-users-traffic-fill ${pct >= 95 ? "is-danger" : pct >= 80 ? "is-warn" : ""}`.trim()}
              style={{ width: `${pct}%` }}
            />
          </div>
        ) : null}
        {cadenceLabel ? (
          <div className="wg-users-traffic-cadence">
            {t("users.resetCadence", { cadence: cadenceLabel })}
          </div>
        ) : null}
      </div>
    </td>
  );
}

function SubscriptionRow({
  sub,
  showOwner,
  selected,
  handlers
}: {
  sub: SubscriptionDTO;
  showOwner: boolean;
  selected: boolean;
  handlers: SubscriptionRowHandlers;
}) {
  const { t, lang } = useI18n();
  const cadenceLabel = t(`users.cadence_${sub.traffic_reset_strategy}`);

  const menuItems: DropdownMenuItem[] = [
    { id: "edit", label: t("users.actionEdit"), onSelect: () => handlers.onEditSub(sub) },
    {
      id: "extend",
      label: usersLabel(lang, "actionExtend"),
      onSelect: () => handlers.onExtendSub(sub)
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

  function stopRowClick(event: MouseEvent) {
    event.stopPropagation();
  }

  return (
    <tr
      className={`wg-sub-row wg-sub-row-clickable ${selected ? "is-selected" : ""}`.trim()}
      onClick={() => handlers.onOpenLinks(sub)}
    >
      <td>
        <div className="wg-sub-name-cell">
          <div className="wg-sub-name-head">
            <span className="wg-sub-name-link">{sub.name}</span>
            <span className={`wg-badge wg-users-status-pill ${statusBadgeClass(sub.status)}`}>
              <span className="wg-users-status-dot" aria-hidden="true" />
              {t(`users.status_${sub.status}`)}
            </span>
          </div>
          {showOwner ? (
            <span className="wg-sub-owner-line">
              {sub.user_display_name
                ? `${sub.user_display_name} (@${sub.username})`
                : `@${sub.username}`}
            </span>
          ) : null}
          {sub.note ? <div className="wg-user-note">{sub.note}</div> : null}
        </div>
      </td>
      <td>
        <ConnectedIpBadge ip={sub.connected_ip} />
      </td>
      <SubscriptionTrafficCell
        usedBytes={sub.traffic_used_bytes}
        limitBytes={sub.traffic_limit_bytes}
        cadenceLabel={cadenceLabel}
      />
      <SubscriptionExpiryCell expireAt={sub.expire_at} />
      <td>
        {sub.chains.length === 0 ? (
          <span className="wg-small wg-muted">{t("users.noChainsBound")}</span>
        ) : (
          <div className="wg-sub-chain-list">
            {sub.chains.map((chain) => (
              <span key={chain.chain_id} className="wg-sub-chain-tag">
                {chain.chain_label || chain.chain_name}
              </span>
            ))}
          </div>
        )}
      </td>
      <td className="wg-col-actions" onClick={stopRowClick}>
        <div className="wg-sub-actions">
          <button
            type="button"
            className="wg-sub-icon-btn is-accent"
            aria-label={`${t("users.actionQrLinks")} (${sub.name})`}
            title={t("users.actionQrLinks")}
            onClick={() => handlers.onOpenLinks(sub)}
          >
            <QrIcon size={13} />
          </button>
          {sub.sub_url ? (
            <button
              type="button"
              className="wg-sub-icon-btn"
              aria-label={`${t("users.actionCopyUrl")} (${sub.name})`}
              title={t("users.actionCopyUrl")}
              onClick={() => handlers.onCopyUrl(sub.sub_url, `${sub.username} · ${sub.name}`)}
            >
              <CopyIcon size={13} />
            </button>
          ) : null}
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
  selectedSubscriptionId = null,
  handlers
}: {
  subscriptions: SubscriptionDTO[];
  selectedSubscriptionId?: number | null;
  handlers: SubscriptionRowHandlers;
}) {
  const { t, lang } = useI18n();
  if (subscriptions.length === 0) {
    return <div className="wg-empty">{t("users.noSubscriptions")}</div>;
  }
  return (
    <div className="wg-users-table-wrap">
      <table className="wg-table wg-users-table">
        <thead>
          <tr>
            <th>{usersLabel(lang, "colSubscriptionProfile")}</th>
            <th>{usersLabel(lang, "colConnectedIp")}</th>
            <th>{t("users.colTraffic")}</th>
            <th>{t("users.colExpires")}</th>
            <th>{t("users.colChains")}</th>
            <th className="wg-col-actions-head">{t("users.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {subscriptions.map((sub) => (
            <SubscriptionRow
              key={sub.id}
              sub={sub}
              showOwner={true}
              selected={selectedSubscriptionId === sub.id}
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
  selectedSubscriptionId,
  subHandlers
}: {
  userSubs: SubscriptionDTO[];
  selectedSubscriptionId: number | null;
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t, lang } = useI18n();
  return (
    <tr className="wg-nested-row wg-users-nested-row">
      <td colSpan={6}>
        <div className="wg-nested-wrap wg-users-nested-well">
          <div className="wg-users-nested-card">
            {userSubs.length === 0 ? (
              <div className="wg-empty" style={{ padding: "14px 12px" }}>
                {t("users.noUserSubscriptions")}
              </div>
            ) : (
              <div className="wg-users-table-wrap">
                <table className="wg-table wg-table-nested wg-users-nested-table">
                  <thead>
                    <tr>
                      <th>
                        {usersLabel(lang, "colSubscription")} ({userSubs.length})
                      </th>
                      <th>{usersLabel(lang, "colConnectedIp")}</th>
                      <th>{t("users.colTraffic")}</th>
                      <th>{t("users.colExpires")}</th>
                      <th>{t("users.colChains")}</th>
                      <th className="wg-col-actions-head">{t("users.colActions")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {userSubs.map((sub) => (
                      <SubscriptionRow
                        key={sub.id}
                        sub={sub}
                        showOwner={false}
                        selected={selectedSubscriptionId === sub.id}
                        handlers={subHandlers}
                      />
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </div>
      </td>
    </tr>
  );
}

function resolveUserConnectedIp(user: UserDTO, userSubs: SubscriptionDTO[]): string | null {
  if (user.connected_ip?.trim()) {
    return user.connected_ip.trim();
  }
  if (user.status !== "active") {
    return null;
  }
  const activeWithIp = userSubs.find(
    (s) => s.status === "active" && Boolean(s.connected_ip?.trim())
  );
  return activeWithIp?.connected_ip?.trim() ?? null;
}

function UserRowWithSubscriptions({
  user,
  userSubs,
  expanded,
  selectedSubscriptionId,
  onToggleExpand,
  userHandlers,
  subHandlers
}: {
  user: UserDTO;
  userSubs: SubscriptionDTO[];
  expanded: boolean;
  selectedSubscriptionId: number | null;
  onToggleExpand: (userId: number) => void;
  userHandlers: UserRowHandlers;
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t } = useI18n();
  const connectedIp = resolveUserConnectedIp(user, userSubs);
  const initials = getUserInitials(user.display_name, user.username);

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
      <tr className={`wg-user-row ${expanded ? "is-expanded" : ""}`.trim()}>
        <td>
          <div className="wg-user-identity">
            <button
              type="button"
              className={`wg-user-expand-btn ${expanded ? "is-expanded" : ""}`.trim()}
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
            <span
              className={`wg-user-avatar ${connectedIp ? "is-online" : ""}`.trim()}
              aria-hidden="true"
            >
              {initials}
            </span>
            <div className="wg-user-meta">
              <div className="wg-user-name-line">
                <strong className="wg-user-name">{user.display_name || user.username}</strong>
              </div>
              <div className="wg-user-handle">
                @{user.username}
                {user.telegram_id ? ` · TG: ${user.telegram_id}` : ""}
              </div>
              {user.note ? <div className="wg-user-note">{user.note}</div> : null}
            </div>
          </div>
        </td>
        <td>
          <span
            className={`wg-badge wg-users-status-pill ${userStatusBadgeClass(user.status)}`}
          >
            <span className="wg-users-status-dot" aria-hidden="true" />
            {user.status === "active" ? t("users.status_active") : t("users.status_disabled")}
          </span>
        </td>
        <td>
          <ConnectedIpBadge ip={connectedIp} />
        </td>
        <SubscriptionTrafficCell
          usedBytes={user.total_traffic_used_bytes}
          limitBytes={user.total_traffic_limit_bytes}
        />
        <td>
          <button
            type="button"
            className={`wg-subs-pill ${expanded ? "is-expanded" : ""}`.trim()}
            onClick={() => onToggleExpand(user.id)}
          >
            {t("users.subsCountPill", {
              active: user.active_subscriptions_count,
              total: user.subscriptions_count
            })}
          </button>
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
          selectedSubscriptionId={selectedSubscriptionId}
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
  selectedSubscriptionId = null,
  onToggleExpand,
  userHandlers,
  subHandlers
}: {
  users: UserDTO[];
  subsByUserId: Map<number, SubscriptionDTO[]>;
  expandedUserIds: Set<number>;
  selectedSubscriptionId?: number | null;
  onToggleExpand: (userId: number) => void;
  userHandlers: UserRowHandlers;
  subHandlers: SubscriptionRowHandlers;
}) {
  const { t, lang } = useI18n();
  if (users.length === 0) {
    return <div className="wg-empty">{t("users.noUsers")}</div>;
  }

  return (
    <div className="wg-users-table-wrap">
      <table className="wg-table wg-users-table">
        <thead>
          <tr>
            <th>{t("users.colUser")}</th>
            <th>{t("users.colStatus")}</th>
            <th>{usersLabel(lang, "colConnectedIp")}</th>
            <th>{t("users.colTraffic")}</th>
            <th>{t("users.colSubscriptions")}</th>
            <th className="wg-col-actions-head">{t("users.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {users.map((user) => (
            <UserRowWithSubscriptions
              key={user.id}
              user={user}
              userSubs={subsByUserId.get(user.id) ?? []}
              expanded={expandedUserIds.has(user.id)}
              selectedSubscriptionId={selectedSubscriptionId}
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
