import type { Schemas } from '@/api/types';
import type { I18nKey, TranslateFn } from '@/i18n';
import { NAV_ITEMS, type NavIconId, isNavItemVisible } from './navConfig';
import type { CommandPaletteAction, CommandPaletteEntity } from './shellTypes';

export const MAX_ENTITY_RESULTS = 40;

export const ENTITY_GROUP_META: Record<
  CommandPaletteEntity['group'],
  { labelKey: I18nKey; iconId: NavIconId }
> = {
  Nodes: { labelKey: 'nav.nodes', iconId: 'nodes' },
  Gateways: { labelKey: 'nav.gateways', iconId: 'gateways' },
  Chains: { labelKey: 'nav.chains', iconId: 'chains' },
  Users: { labelKey: 'nav.usersShort', iconId: 'users' },
  Subscriptions: { labelKey: 'nav.subscriptions', iconId: 'subscriptions' },
  Alerts: { labelKey: 'nav.alerts', iconId: 'alerts' },
};

export interface PaletteEntry {
  id: string;
  group: string;
  iconId?: NavIconId;
  isQuickAction?: boolean;
  label: string;
  subtitle?: string;
  onSelect: () => void;
}

export interface BuildPaletteEntriesInput {
  query: string;
  adminRole?: Schemas['AdminRole'] | null;
  entities: CommandPaletteEntity[];
  quickActions?: CommandPaletteAction[];
  pendingChangesCount: number;
  onApplyPendingChanges?: () => void;
  serverSearchActive: boolean;
  onNavigateTarget: (to: string) => void;
  onNavigateNodeNew: () => void;
  onNavigateChainNew: () => void;
  onNavigateUserNew: () => void;
  onNavigateSubNew: () => void;
  onNavigateGatewayNew: () => void;
  onNavigateMirrorNew: () => void;
  onNavigateProviderNew: () => void;
  onNavigateAdmins: () => void;
  onNavigateAccount: () => void;
  t: TranslateFn;
}

export function buildPaletteEntries(input: BuildPaletteEntriesInput): {
  entries: PaletteEntry[];
  truncatedEntityCount: number;
} {
  const {
    query,
    adminRole,
    entities,
    quickActions,
    pendingChangesCount,
    onApplyPendingChanges,
    serverSearchActive,
    t,
  } = input;
  const needle = query.trim().toLowerCase();
  const canMutate = adminRole === 'owner' || adminRole === 'operator';

  const defaultActions: CommandPaletteAction[] =
    quickActions ??
    (canMutate
      ? [
          ...(pendingChangesCount > 0 && onApplyPendingChanges
            ? [
                {
                  id: 'action-apply-pending',
                  label: t('nav.commandActionApplyPending'),
                  subtitle: t('nav.commandActionApplyPendingSub', { count: pendingChangesCount }),
                  onSelect: onApplyPendingChanges,
                },
              ]
            : []),
          {
            id: 'action-add-node',
            label: t('nav.commandActionAddNode'),
            subtitle: t('nav.commandActionAddNodeSub'),
            onSelect: input.onNavigateNodeNew,
          },
          {
            id: 'action-create-chain',
            label: t('nav.commandActionCreateChain'),
            subtitle: t('nav.commandActionCreateChainSub'),
            onSelect: input.onNavigateChainNew,
          },
          {
            id: 'action-add-user',
            label: t('nav.commandActionAddUser'),
            subtitle: t('nav.commandActionAddUserSub'),
            onSelect: input.onNavigateUserNew,
          },
          {
            id: 'action-add-subscription',
            label: t('nav.commandActionAddSubscription'),
            subtitle: t('nav.commandActionAddSubscriptionSub'),
            onSelect: input.onNavigateSubNew,
          },
          {
            id: 'action-add-gateway',
            label: t('nav.commandActionAddGateway'),
            subtitle: t('nav.commandActionAddGatewaySub'),
            onSelect: input.onNavigateGatewayNew,
          },
          {
            id: 'action-add-mirror',
            label: t('nav.commandActionAddMirror'),
            subtitle: t('nav.commandActionAddMirrorSub'),
            onSelect: input.onNavigateMirrorNew,
          },
          {
            id: 'action-add-provider',
            label: t('nav.commandActionAddProvider'),
            subtitle: t('nav.commandActionAddProviderSub'),
            onSelect: input.onNavigateProviderNew,
          },
        ]
      : []);

  const navGroup = t('nav.commandGroupNavigation');
  const quickGroup = t('nav.commandGroupQuickActions');

  const navEntries: PaletteEntry[] = [
    ...NAV_ITEMS.filter((item) => isNavItemVisible(item, adminRole)).map((item) => ({
      id: `nav-${item.id}`,
      group: navGroup,
      iconId: item.iconId,
      label: t(item.labelKey),
      subtitle: t(item.sectionLabelKey),
      onSelect: () => input.onNavigateTarget(item.to),
    })),
    ...(adminRole === 'owner'
      ? [
          {
            id: 'nav-admins',
            group: navGroup,
            iconId: 'admins' as const,
            label: t('nav.admins'),
            subtitle: t('nav.sectionAdmins'),
            onSelect: input.onNavigateAdmins,
          },
        ]
      : []),
    {
      id: 'nav-account',
      group: navGroup,
      iconId: 'account' as const,
      label: t('nav.account'),
      subtitle: t('nav.sectionAccount'),
      onSelect: input.onNavigateAccount,
    },
  ];

  const actionEntries: PaletteEntry[] = defaultActions.map((act) => ({
    id: act.id,
    group: quickGroup,
    isQuickAction: true,
    label: act.label,
    subtitle: act.subtitle,
    onSelect: act.onSelect,
  }));

  const matchesNeedle = (entry: PaletteEntry) =>
    !needle ||
    entry.label.toLowerCase().includes(needle) ||
    (entry.subtitle?.toLowerCase().includes(needle) ?? false) ||
    entry.group.toLowerCase().includes(needle);

  const matchedNavAndActions = [...navEntries, ...actionEntries].filter(matchesNeedle);
  const matchedEntities: PaletteEntry[] = [];
  for (const ent of entities) {
    const meta = ENTITY_GROUP_META[ent.group];
    const entry: PaletteEntry = {
      id: `entity-${ent.id}`,
      group: meta ? t(meta.labelKey) : ent.group,
      iconId: meta?.iconId,
      label: ent.title,
      subtitle: ent.subtitle,
      onSelect: () => input.onNavigateTarget(ent.to),
    };
    const keep = (serverSearchActive && ent.group !== 'Alerts') || matchesNeedle(entry);
    if (keep) {
      matchedEntities.push(entry);
    }
  }
  const cappedEntities = matchedEntities.slice(0, MAX_ENTITY_RESULTS);

  return {
    entries: [...matchedNavAndActions, ...cappedEntities],
    truncatedEntityCount: Math.max(0, matchedEntities.length - cappedEntities.length),
  };
}
