import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { nodesApi } from '../api/nodes.queries';
import {
  type DnsSyncDisabledReasonKey,
  resolveNodeDnsSyncPreview,
  summarizeDnsSyncChanges,
} from '../model/dnsSync';

export interface PostSaveDnsSyncOutcome {
  dnsSyncRes: Schemas['NodeDNSSyncResponse'] | null;
  dnsSyncDesc: string | null;
  dnsSyncErr: string | null;
}

export function formatDnsSyncErrorMessage(err: unknown, t: TranslateFn): string {
  if (err instanceof ApiError) {
    return err.error || err.message;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return t('nodes.dnsSync.failedFallback');
}

export function getDnsSyncDisabledReasonText(
  key: DnsSyncDisabledReasonKey | null,
  t: TranslateFn,
): string | undefined {
  if (!key) return undefined;
  return t(`nodes.dnsSync.disabledReasons.${key}`);
}

export function formatDnsSyncSuccessDescription(res: Schemas['NodeDNSSyncResponse'], t: TranslateFn): string {
  const counts = summarizeDnsSyncChanges(res.changes);
  return t('nodes.dnsSync.toastSuccessDesc', {
    domain: res.domain,
    created: counts.created,
    updated: counts.updated,
    unchanged: counts.unchanged,
  });
}

export function resolveDnsSyncPreviewForForm(params: {
  canManageDns: boolean;
  publicDomain?: string | null;
  publicIpv4?: string | null;
  publicIpv6?: string | null;
  publishIpv6?: boolean;
  dnsMeta?: Record<string, string> | null;
  t: TranslateFn;
}) {
  const preview = resolveNodeDnsSyncPreview(params);
  const disabledReason = params.canManageDns
    ? getDnsSyncDisabledReasonText(preview.disabledReasonKey, params.t)
    : undefined;
  return { preview, disabledReason };
}

export async function runPostSaveDnsSync(params: {
  nodeId: number;
  shouldSync: boolean;
  t: TranslateFn;
}): Promise<PostSaveDnsSyncOutcome> {
  if (!params.shouldSync) {
    return { dnsSyncRes: null, dnsSyncDesc: null, dnsSyncErr: null };
  }
  try {
    const dnsSyncRes = await nodesApi.syncDns(params.nodeId);
    return {
      dnsSyncRes,
      dnsSyncDesc: formatDnsSyncSuccessDescription(dnsSyncRes, params.t),
      dnsSyncErr: null,
    };
  } catch (err) {
    return {
      dnsSyncRes: null,
      dnsSyncDesc: null,
      dnsSyncErr: formatDnsSyncErrorMessage(err, params.t),
    };
  }
}
