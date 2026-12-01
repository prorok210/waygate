export type AuditActionTone = 'ok' | 'crit' | 'warn' | 'info' | 'violet' | 'muted';

export const AUDIT_PAGE_SIZES = [50, 100, 250] as const;
export type AuditPageSize = (typeof AUDIT_PAGE_SIZES)[number];

export function classifyAuditActionTone(action: string): AuditActionTone {
  const lower = action.toLowerCase();
  if (/(delete|revoke|disable|rollback|fail|remove)/.test(lower)) {
    return 'crit';
  }
  if (/(security|webhook|totp|2fa|password)/.test(lower)) {
    return 'violet';
  }
  if (/(rotate|restart|mute|reset|reboot|unmute)/.test(lower)) {
    return 'warn';
  }
  if (/(create|enable|login|verify|complete|activate|add)/.test(lower)) {
    return 'ok';
  }
  if (/(update|sync|probe|plan|gate|cutover|patch)/.test(lower)) {
    return 'info';
  }
  return 'muted';
}

export function parseAuditPageSize(raw: string | null): AuditPageSize {
  if (raw === '100') return 100;
  if (raw === '250') return 250;
  return 50;
}

export function parseInitialAuditPage(raw: string | null): number {
  const parsed = Number.parseInt(raw ?? '0', 10);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : 0;
}

export function summarizeAuditMeta(meta: Record<string, string> | null | undefined): string {
  if (!meta) return '—';
  const entries = Object.entries(meta);
  if (entries.length === 0) return '—';
  const preview = entries
    .slice(0, 2)
    .map(([k, v]) => `${k}=${v}`)
    .join(', ');
  return entries.length > 2 ? `${preview} (+${entries.length - 2})` : preview;
}
