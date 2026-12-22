import type { Schemas } from '@/api/types';
import type { ChainDraft, GraphValidationIssue } from './chainDraft';
import { DEFAULT_DIRECT_PORT, DEFAULT_PUBLIC_PORT } from './chainEntryPort';

export function validateSNIMuxEntryPort(
  draft: ChainDraft,
  terminatingHopIdx: number,
  terminatingNode: Schemas['NodeDTO'] | null,
  issues: GraphValidationIssue[],
): void {
  if (
    draft.clientInboundTag.trim() !== '' ||
    terminatingHopIdx !== 0 ||
    terminatingNode === null ||
    !(terminatingNode.behind_sni_mux || terminatingNode.exit_sni_mux) ||
    !Number.isInteger(draft.entryPort) ||
    draft.entryPort <= 0 ||
    draft.entryPort === DEFAULT_PUBLIC_PORT
  ) {
    return;
  }
  const directPort = terminatingNode.direct_port || DEFAULT_DIRECT_PORT;
  if (draft.entryPort === directPort) {
    issues.push({
      field: 'entryPort',
      severity: 'error',
      message: `Entry port ${draft.entryPort} collides with direct_port (${directPort}) reserved for behind_sni_mux on ${terminatingNode.name}. Use 0 or ${DEFAULT_PUBLIC_PORT} for sni_mux, or choose another port.`,
    });
  }
}
