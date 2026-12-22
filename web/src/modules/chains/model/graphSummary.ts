import type { I18nKey, TranslateFn } from '@/i18n';
import type { GraphAnalysis, GraphValidationIssue } from './chainDraft';

export type GraphValidationIssueCode =
  | 'nameRequired'
  | 'nameTooLong'
  | 'nameInvalidChars'
  | 'labelInvalid'
  | 'entryPortInvalid'
  | 'gatewayRequired'
  | 'gatewayNotFound'
  | 'gatewayNotPermitted'
  | 'hopsRange'
  | 'hop0MustBeNode'
  | 'needsTerminatingNode';

const ISSUE_KEY_BY_CODE: Record<GraphValidationIssueCode, I18nKey> = {
  nameRequired: 'chains.validation.nameRequired',
  nameTooLong: 'chains.validation.nameTooLong',
  nameInvalidChars: 'chains.validation.nameInvalidChars',
  labelInvalid: 'chains.validation.labelInvalid',
  entryPortInvalid: 'chains.validation.entryPortInvalid',
  gatewayRequired: 'chains.validation.gatewayRequired',
  gatewayNotFound: 'chains.validation.gatewayNotFound',
  gatewayNotPermitted: 'chains.validation.gatewayNotPermitted',
  hopsRange: 'chains.validation.hopsRange',
  hop0MustBeNode: 'chains.validation.hop0MustBeNode',
  needsTerminatingNode: 'chains.validation.needsTerminatingNode',
};

export function formatLocalizedChainIssue(
  issue: GraphValidationIssue | undefined,
  t: TranslateFn,
): string | undefined {
  if (!issue) return undefined;
  if (issue.code) {
    return t(ISSUE_KEY_BY_CODE[issue.code], issue.vars);
  }
  return issue.message;
}

export function formatLocalizedGraphSummary(analysis: GraphAnalysis, t: TranslateFn): string {
  const desc = analysis.summaryDescriptor;
  switch (desc.kind) {
    case 'error':
      return formatLocalizedChainIssue(desc.issue, t) ?? desc.message ?? t('chains.validation.failed');
    case 'disabled':
      return t('chains.validation.disabled');
    case 'blackhole':
      return t('chains.validation.blackhole');
    case 'valid_with_relay':
      return t('chains.validation.validWithRelay', {
        relay: desc.relayName ?? t('chains.validation.hopFallback', { index: desc.relayIndex }),
        term: desc.termName ?? t('chains.validation.hopFallback', { index: desc.termIndex }),
      });
    case 'valid_direct':
      return t('chains.validation.validDirect', {
        term: desc.termName ?? t('chains.validation.hopFallback', { index: desc.termIndex }),
      });
  }
}
