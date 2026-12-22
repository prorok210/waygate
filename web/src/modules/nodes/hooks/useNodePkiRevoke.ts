import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '@/api/client';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n } from '@/i18n';
import { nodesMutations } from '../api/nodes.mutations';
import { nodesKeys } from '../api/nodes.queries';

const NORMALIZED_HEX_SERIAL_RE = /^[0-9a-f]{1,64}$/;

export function normalizeManualCertSerialHex(raw: string): string {
  return raw.trim().toLowerCase().replace(/[:-]/g, '').replace(/^0x/, '').replace(/^0+/, '');
}

export function useNodePkiRevoke(nodeId: number | null, nodeName: string) {
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const { t } = useI18n();

  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState('');
  const [manualSerial, setManualSerial] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<Schemas['RevokeNodePKIResponse'] | null>(null);

  const mutation = useMutation(nodesMutations.revokePkiCert());

  const reset = () => {
    setReason('');
    setManualSerial('');
    setError(null);
    setResult(null);
    mutation.reset();
  };

  const openDialog = () => {
    reset();
    setOpen(true);
  };

  const closeDialog = () => {
    if (mutation.isPending) return;
    setOpen(false);
    reset();
  };

  const handleOpenChange = (next: boolean) => {
    if (next) {
      openDialog();
      return;
    }
    closeDialog();
  };

  const submit = (hasKnownSerial: boolean) => {
    if (nodeId === null || mutation.isPending) return;
    setError(null);

    const normalizedManualSerial = normalizeManualCertSerialHex(manualSerial);
    if (!hasKnownSerial && !NORMALIZED_HEX_SERIAL_RE.test(normalizedManualSerial)) {
      setError(t('nodes.mtls.revokeManualSerialRequired'));
      return;
    }

    const body: Schemas['RevokeNodePKIRequest'] = {};
    if (!hasKnownSerial) {
      body.serial_hex = normalizedManualSerial;
    }
    const trimmedReason = reason.trim();
    if (trimmedReason) {
      body.reason = trimmedReason;
    }

    mutation.mutate(
      { id: nodeId, body },
      {
        onSuccess: (res) => {
          setResult(res);
          setError(null);
          void queryClient.invalidateQueries({ queryKey: nodesKeys.detail(nodeId) });
          void queryClient.invalidateQueries({ queryKey: nodesKeys.all() });
          toast({
            severity: 'success',
            title: t('nodes.mtls.revokeToastTitle', { name: nodeName }),
            description: t('nodes.mtls.revokeToastDescription', {
              serial: res.serial_hex,
              closed: res.sessions_closed,
            }),
          });
        },
        onError: (err) => {
          if (err instanceof ApiError) {
            setError(err.message);
          } else if (err instanceof Error) {
            setError(err.message);
          } else {
            setError(t('nodes.mtls.revokeErrorFallback'));
          }
        },
      },
    );
  };

  return {
    open,
    reason,
    setReason,
    manualSerial,
    setManualSerial,
    error,
    result,
    isPending: mutation.isPending,
    openDialog,
    closeDialog,
    handleOpenChange,
    submit,
  };
}
