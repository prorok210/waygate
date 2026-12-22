import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { alertsMutations } from '../api/alerts.mutations';
import { alertsKeys } from '../api/alerts.queries';
import { extractAlertApiError } from '../model/alertMetadata';

export interface UseAlertsMutationsOptions {
  rules: readonly Schemas['AlertRuleDTO'][];
  onDeleteRuleDone: () => void;
  onDeleteRuleConflict: (rule: Schemas['AlertRuleDTO'], message: string) => void;
  onUnmuteDone: () => void;
}

export function useAlertsMutations({
  rules,
  onDeleteRuleDone,
  onDeleteRuleConflict,
  onUnmuteDone,
}: UseAlertsMutationsOptions) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const toggleRuleMutation = useMutation({
    ...alertsMutations.patchRule(),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      toast({
        severity: 'success',
        title: updated.enabled ? t('alerts.toasts.ruleEnabled') : t('alerts.toasts.ruleDisabled'),
        description: updated.name,
      });
    },
    onError: (err) => {
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleUpdateFailed'),
        description: parsed.message,
      });
    },
  });

  const clearRuleMuteMutation = useMutation({
    ...alertsMutations.patchRule(),
    onSuccess: (updated) => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      toast({
        severity: 'success',
        title: t('alerts.toasts.ruleMuteCleared'),
        description: t('alerts.toasts.ruleMuteClearedDesc', { name: updated.name }),
      });
    },
    onError: (err) => {
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleMuteClearFailed'),
        description: parsed.message,
      });
    },
  });

  const deleteRuleMutation = useMutation({
    ...alertsMutations.removeRule(),
    onSuccess: (_res, ruleId) => {
      const rule = rules.find((item) => item.id === ruleId);
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      onDeleteRuleDone();
      toast({
        severity: 'success',
        title: t('alerts.toasts.ruleDeleted'),
        description: rule?.name ?? `#${ruleId}`,
      });
    },
    onError: (err, ruleId) => {
      const rule = rules.find((item) => item.id === ruleId);
      onDeleteRuleDone();
      const parsed = extractAlertApiError(err);
      if (parsed.status === 409 && rule) {
        onDeleteRuleConflict(rule, parsed.message);
        return;
      }
      toast({
        severity: 'error',
        title: t('alerts.toasts.ruleDeleteFailed'),
        description: parsed.message,
      });
    },
  });

  const unmuteMutation = useMutation({
    ...alertsMutations.removeMute(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: alertsKeys.mutes() });
      void queryClient.invalidateQueries({ queryKey: alertsKeys.rules() });
      onUnmuteDone();
      toast({ severity: 'success', title: t('alerts.toasts.muteRemoved') });
    },
    onError: (err) => {
      onUnmuteDone();
      const parsed = extractAlertApiError(err);
      toast({
        severity: 'error',
        title: t('alerts.toasts.muteRemoveFailed'),
        description: parsed.message,
      });
    },
  });

  return {
    toggleRuleMutation,
    clearRuleMuteMutation,
    deleteRuleMutation,
    unmuteMutation,
  };
}
