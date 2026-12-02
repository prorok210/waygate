import type { TranslateFn } from '@/i18n';
import type { GraphAnalysis } from './chainDraft';

export function formatLocalizedGraphSummary(analysis: GraphAnalysis, t: TranslateFn): string {
  const desc = analysis.summaryDescriptor;
  switch (desc.kind) {
    case 'error':
      return desc.message ?? t('chains.validation.failed');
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
