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

export function parseInitialAuditPage(offsetRaw: string | null, pageSize = 50): number {
  const offset = offsetRaw ? Number.parseInt(offsetRaw, 10) : 0;
  if (!Number.isFinite(offset) || offset <= 0) return 0;
  return Math.floor(offset / pageSize);
}

export function summarizeAuditMeta(meta: Record<string, unknown> | null | undefined): string {
  if (!meta) return '{}';
  const raw = JSON.stringify(meta);
  if (raw.length <= 72) return raw;
  return `${raw.slice(0, 69)}…`;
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
