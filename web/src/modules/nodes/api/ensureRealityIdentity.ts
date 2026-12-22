import type { Schemas } from '@/api/types';
import { supportsRealityIdentityCore } from '../model/nodeValidation';
import { nodesApi } from './nodes.queries';

/**
 * Auto-provisions a missing REALITY keypair and fallback SNI when activating a
 * REALITY-capable core (`xray` or `singbox`). Swallows errors so callers can
 * proceed with the drafted configuration even if fallback provisioning fails.
 */
export async function ensureNodeRealityIdentity(
  nodeId: number,
  coreType: string | undefined,
  node: Schemas['NodeDTO'] | undefined,
): Promise<Schemas['NodeDTO'] | undefined> {
  if (!node || !supportsRealityIdentityCore(coreType)) return node;
  if (node.reality_public_key && node.reality_sni) return node;
  try {
    const patch: Schemas['PatchNodeRequest'] = {};
    if (!node.reality_public_key) {
      const pair = await nodesApi.realityKeygen();
      patch.reality_private_key = pair.private_key;
      patch.reality_public_key = pair.public_key;
      if (!node.reality_short_id && pair.short_id) {
        patch.reality_short_id = pair.short_id;
      }
    }
    if (!node.reality_sni) {
      const safeLabel =
        node.name
          .toLowerCase()
          .replace(/[^a-z0-9-]+/g, '-')
          .replace(/^-+|-+$/g, '') || 'node';
      patch.reality_sni = node.public_domain || `${safeLabel}.example.com`;
    }
    return await nodesApi.patch(nodeId, patch);
  } catch {
    return node;
  }
}
