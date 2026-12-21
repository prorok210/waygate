import { useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import type { AnyFormApi } from '@tanstack/react-form';
import { ApiError } from '@/api/client';
import type { AgentProbeResponse } from '@/api/types';
import { useI18n } from '@/i18n';
import { nodesApi } from '../api/nodes.queries';
import type { AddNodeFormValues } from '../model/addNode.schema';
import { validateAgentAddr } from '../model/nodeValidation';

export type ProbeAutoFilledField = 'publicIpv4' | 'publicIpv6' | 'wgIp';

export function useAddNodeProbe(params: { form: AnyFormApi; isIpLockedByProvider: boolean }) {
  const { form, isIpLockedByProvider } = params;
  const { t } = useI18n();
  const [probeResult, setProbeResult] = useState<AgentProbeResponse | null>(null);
  const [probeError, setProbeError] = useState<string | null>(null);
  const [autoFilledFields, setAutoFilledFields] = useState<ProbeAutoFilledField[]>([]);
  const [preservedUserFields, setPreservedUserFields] = useState(false);

  const probeMutation = useMutation({
    mutationFn: (agentAddr: string) => nodesApi.probeAgent(agentAddr),
    onSuccess: (res) => {
      setProbeResult(res);
      setProbeError(null);

      const current = form.state.values as AddNodeFormValues;
      const filled: ProbeAutoFilledField[] = [];
      let preserved = false;

      if (!isIpLockedByProvider && res.detected_ipv4) {
        if (!current.publicIpv4.trim()) {
          form.setFieldValue('publicIpv4', res.detected_ipv4);
          filled.push('publicIpv4');
        } else if (current.publicIpv4.trim() !== res.detected_ipv4) {
          preserved = true;
        }
      }
      if (!isIpLockedByProvider && res.detected_ipv6) {
        if (!current.publicIpv6.trim()) {
          form.setFieldValue('publicIpv6', res.detected_ipv6);
          filled.push('publicIpv6');
        } else if (current.publicIpv6.trim() !== res.detected_ipv6) {
          preserved = true;
        }
      }
      if (res.detected_wg_ip) {
        if (!current.wgIp.trim()) {
          form.setFieldValue('wgIp', res.detected_wg_ip);
          filled.push('wgIp');
        } else if (current.wgIp.trim() !== res.detected_wg_ip) {
          preserved = true;
        }
      }

      setAutoFilledFields(filled);
      setPreservedUserFields(preserved);
    },
    onError: (err) => {
      setProbeResult(null);
      setAutoFilledFields([]);
      setPreservedUserFields(false);
      if (err instanceof ApiError) {
        setProbeError(`${err.code}: ${err.error}`);
      } else {
        setProbeError(err instanceof Error ? err.message : t('nodes.addDrawer.probeFailedFallback'));
      }
    },
  });

  const clearProbeState = () => {
    setProbeResult(null);
    setProbeError(null);
    setAutoFilledFields([]);
    setPreservedUserFields(false);
  };

  const handleProbeAgent = () => {
    const addr = (form.state.values as AddNodeFormValues).agentAddr.trim();
    const addrErr = validateAgentAddr(addr);
    if (addrErr) {
      form.setFieldMeta('agentAddr', (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: addrErr },
      }));
      clearProbeState();
      return;
    }
    setProbeError(null);
    probeMutation.mutate(addr);
  };

  return {
    result: probeResult,
    error: probeError,
    isPending: probeMutation.isPending,
    autoFilledFields,
    preservedUserFields,
    checkAgent: handleProbeAgent,
    clearProbeState,
  };
}
