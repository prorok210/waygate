export type AuditActionTone = 'ok' | 'crit' | 'warn' | 'info' | 'violet' | 'muted';

export const AUDIT_PAGE_SIZES = [50, 100, 250] as const;
export type AuditPageSize = (typeof AUDIT_PAGE_SIZES)[number];

export type AuditActionGroupKey = 'nodes' | 'routing' | 'users' | 'alerts' | 'dnsSettings' | 'authAdmins';

export const AUDIT_ACTION_GROUPS: ReadonlyArray<{
  key: AuditActionGroupKey;
  actions: readonly string[];
}> = [
  {
    key: 'nodes',
    actions: [
      'node.create',
      'node.update',
      'node.delete',
      'node.sync',
      'node.restart',
      'node.dns.sync',
      'node.dns.sync.failed',
      'node.enroll',
      'node.config.update',
      'node.config.reset',
      'node.config.reveal_secrets',
      'node.core.switch',
      'node.core.install',
      'node.core.reinstall',
      'node.probe_agent',
      'node.reality_keygen',
      'node.tls_cert.renew',
      'node.pki.revoke',
      'node.join_token.create',
      'node.join_token.revoke',
    ],
  },
  {
    key: 'routing',
    actions: [
      'chain.create',
      'chain.update',
      'chain.delete',
      'chain.probe',
      'gateway.create',
      'gateway.update',
      'gateway.delete',
      'gateway.probe',
      'gateway.probe_raw',
      'cluster.apply',
    ],
  },
  {
    key: 'users',
    actions: [
      'user.create',
      'user.update',
      'user.delete',
      'subscription.create',
      'subscription.update',
      'subscription.delete',
      'subscription.rotate_token',
      'mirror.create',
      'mirror.update',
      'mirror.delete',
      'mirror.check',
      'mirror.renew',
    ],
  },
  {
    key: 'alerts',
    actions: [
      'alert_rule.create',
      'alert_rule.update',
      'alert_rule.delete',
      'alert_rule.mute',
      'alert_rule.unmute',
      'alert_mute.create',
      'alert_mute.delete',
      'security.webhook.event',
      'ip.checks.run',
      'notify.test',
      'notify.test.failed',
    ],
  },
  {
    key: 'dnsSettings',
    actions: [
      'provider.create',
      'provider.update',
      'provider.delete',
      'provider.test',
      'provider.zones.list',
      'settings.general.update',
      'settings.core.update',
      'settings.subscription_page.update',
      'settings.subscription_page.reset',
      'settings.mirrors.update',
      'settings.telegram.update',
    ],
  },
  {
    key: 'authAdmins',
    actions: [
      'auth.login.success',
      'auth.login.failed',
      'auth.login.challenge',
      'auth.logout',
      'auth.totp.setup',
      'auth.totp.enable',
      'auth.totp.disable',
      'auth.totp.disable.failed',
      'auth.totp.failed',
      'auth.totp.throttled',
      'auth.totp.backoff_triggered',
      'auth.password.change',
      'auth.password.change.failed',
      'auth.step_up.verified',
      'auth.step_up.failed',
      'auth.step_up.session_revoked',
      'auth.session.revoke',
      'auth.sessions.revoke_others',
      'admin.create',
      'admin.role.update',
      'admin.password.reset',
      'admin.delete',
    ],
  },
];

export const KNOWN_AUDIT_ACTIONS: ReadonlySet<string> = new Set(
  AUDIT_ACTION_GROUPS.flatMap((group) => group.actions),
);

export const AUDIT_TARGET_KINDS = [
  'admin',
  'alert_event',
  'alert_mute',
  'alert_rule',
  'auth',
  'chain',
  'cluster',
  'gateway',
  'ip_check',
  'mirror',
  'node',
  'node_join_token',
  'notify',
  'provider',
  'session',
  'settings',
  'subscription',
  'user',
] as const;

export const KNOWN_AUDIT_TARGET_KINDS: ReadonlySet<string> = new Set(AUDIT_TARGET_KINDS);

export function collectExtraAuditValues(
  known: ReadonlySet<string>,
  candidates: readonly (string | undefined)[],
): string[] {
  const extras = new Set<string>();
  for (const raw of candidates) {
    const trimmed = raw?.trim();
    if (trimmed && !known.has(trimmed)) {
      extras.add(trimmed);
    }
  }
  return Array.from(extras).sort();
}

export function classifyAuditActionTone(action: string): AuditActionTone {
  const lower = action.toLowerCase();
  if (/(delete|revoke|disable|rollback|fail|remove)/.test(lower)) {
    return 'crit';
  }
  if (/(security|webhook|totp|2fa|password)/.test(lower)) {
    return 'violet';
  }
  if (/(restart|mute|reset|unmute)/.test(lower)) {
    return 'warn';
  }
  if (/(create|enable|login|verify|complete|activate|add)/.test(lower)) {
    return 'ok';
  }
  if (/(update|sync|probe|patch)/.test(lower)) {
    return 'info';
  }
  return 'muted';
}

export function parseAuditPageSize(raw: string | null): AuditPageSize {
  if (raw === '100') return 100;
  if (raw === '250') return 250;
  return 50;
}

export function parseInitialAuditPage(offsetRaw: string | null, pageSize = 50): number {
  const offset = offsetRaw ? Number.parseInt(offsetRaw, 10) : 0;
  if (!Number.isFinite(offset) || offset <= 0) return 0;
  return Math.floor(offset / pageSize);
}

export function summarizeAuditMeta(meta: Record<string, unknown> | null | undefined): string {
  if (!meta) return '—';
  const entries = Object.entries(meta);
  if (entries.length === 0) return '—';
  const formatted = entries
    .map(([key, value]) => {
      const val =
        typeof value === 'string'
          ? value
          : typeof value === 'number' || typeof value === 'boolean'
            ? String(value)
            : value === null
              ? 'null'
              : JSON.stringify(value);
      return `${key}: ${val}`;
    })
    .join(' · ');
  if (formatted.length <= 96) return formatted;
  return `${formatted.slice(0, 93)}…`;
}

export function extractAuditApiError(err: unknown, fallback: string): string {
  if (typeof err === 'object' && err !== null && 'error' in err && typeof err.error === 'string') {
    return err.error;
  }
  if (err instanceof Error) {
    return err.message;
  }
  return fallback;
}
