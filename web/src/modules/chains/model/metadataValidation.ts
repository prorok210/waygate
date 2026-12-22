import type { Schemas } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
import type { ChainDraft, GraphValidationIssue } from './chainDraft';

export function formatEntryPortInput(port: number): string {
  return port > 0 ? String(port) : '';
}

export function parseChainEntryPortInput(raw: string): { value: number | null; error: string | null } {
  if (raw.trim() === '') return { value: 0, error: null };
  return parseStrictPort(raw, { label: 'Entry port', allowZero: true });
}

const SAFE_CHAIN_NAME_RE = /^[A-Za-z0-9_.-]+$/;

function hasControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function validateChainMetadata(
  draft: ChainDraft,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
  issues: GraphValidationIssue[],
): void {
  const trimmedName = draft.name.trim();
  if (!trimmedName) {
    issues.push({
      field: 'name',
      severity: 'error',
      code: 'nameRequired',
      message: 'Chain name is required.',
    });
  } else if (trimmedName.length > 128) {
    issues.push({
      field: 'name',
      severity: 'error',
      code: 'nameTooLong',
      message: 'Chain name must be 128 characters or fewer.',
    });
  } else if (!SAFE_CHAIN_NAME_RE.test(trimmedName) || hasControlChars(trimmedName)) {
    issues.push({
      field: 'name',
      severity: 'error',
      code: 'nameInvalidChars',
      message: 'Chain name may only contain letters, digits, ".", "_", and "-" (no spaces or slashes).',
    });
  }

  const trimmedLabel = draft.label.trim();
  if (trimmedLabel.length > 64 || hasControlChars(trimmedLabel) || /[\r\n\t]/.test(trimmedLabel)) {
    issues.push({
      field: 'label',
      severity: 'error',
      code: 'labelInvalid',
      message: 'Display label must be 64 printable characters or fewer.',
    });
  }

  if (!Number.isInteger(draft.entryPort) || draft.entryPort < 0 || draft.entryPort > 65535) {
    issues.push({
      field: 'entryPort',
      severity: 'error',
      code: 'entryPortInvalid',
      message: 'Entry port must be an integer between 0 (auto) and 65535.',
    });
  }

  if (draft.egressMode === 'gateway') {
    if (draft.gatewayId === null || draft.gatewayId <= 0) {
      issues.push({
        field: 'gatewayId',
        severity: 'error',
        code: 'gatewayRequired',
        message: 'Select an egress gateway when Egress Mode is Gateway.',
      });
    } else if (!gatewaysById.has(draft.gatewayId)) {
      issues.push({
        field: 'gatewayId',
        severity: 'error',
        code: 'gatewayNotFound',
        vars: { id: draft.gatewayId },
        message: `Egress gateway #${draft.gatewayId} was not found.`,
      });
    }
  } else if (draft.gatewayId !== null) {
    issues.push({
      field: 'gatewayId',
      severity: 'error',
      code: 'gatewayNotPermitted',
      message: 'Chain-level gateway_id is only permitted when Egress Mode is Gateway.',
    });
  }
}
