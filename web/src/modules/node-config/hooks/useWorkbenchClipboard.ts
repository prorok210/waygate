import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { formatJsonText } from '../model/nodeCoreModel';
import type { WorkbenchValidationIssue } from '../model/workbenchValidation';

export function useWorkbenchClipboard() {
  const { toast, dismiss } = useToast();
  const { t } = useI18n();

  const copyTextWithToast = async (text: string, masked: boolean, customTitle?: string) => {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      toast({
        severity: masked ? 'warning' : 'success',
        title:
          customTitle ?? (masked ? t('nodes.workbench.copiedMaskedTitle') : t('nodes.workbench.copiedTitle')),
        description: masked ? t('nodes.workbench.copiedMaskedDescription') : undefined,
      });
    } catch {
      toast({ severity: 'error', title: t('nodes.workbench.clipboardUnavailable') });
    }
  };

  const formatJsonWithToast = (raw: string, onFormatted: (formatted: string) => void) => {
    const result = formatJsonText(raw);
    if (!result.ok || result.formatted === undefined) {
      toast({
        severity: 'error',
        title: t('nodes.workbench.invalidJsonTitle'),
        description: result.error ?? t('nodes.workbench.invalidJson'),
      });
      return;
    }
    onFormatted(result.formatted);
  };

  const notifyValidationIssue = (issue: WorkbenchValidationIssue, onRevealSecrets: () => void) => {
    toast({
      id: issue.offerRevealSecrets ? 'workbench-secrets-masked' : undefined,
      severity: issue.severity,
      title: issue.title,
      description: issue.description,
      action: issue.offerRevealSecrets
        ? { label: t('nodes.workbench.revealSecrets'), onClick: onRevealSecrets }
        : undefined,
    });
  };

  const notifyRevealToggle = (nextReveal: boolean) => {
    dismiss('workbench-secrets-masked');
    if (nextReveal) {
      toast({
        id: 'workbench-secrets-revealed',
        severity: 'warning',
        title: t('nodes.workbench.secretsRevealedTitle'),
        description: t('nodes.workbench.secretsRevealedMessage'),
      });
    } else {
      dismiss('workbench-secrets-revealed');
    }
  };

  return { copyTextWithToast, formatJsonWithToast, notifyValidationIssue, notifyRevealToggle };
}
