import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { gatewaysApi, queryKeys } from '../../api/queries';
import type { GatewayDTO, UpstreamProtocol } from '../../api/types';
import {
  Button,
  FormField,
  IngressProtocolBadge,
  InlineAlertBanner,
  SlideOverInspector,
  TextInput,
  Textarea,
  useToast,
} from '../../components/ui';
import { IngressConfigForm } from './IngressConfigForm';

export interface GatewayFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
}

interface GatewayFormDrawerBodyProps {
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
}

function GatewayFormDrawerBody({ onOpenChange, editingGateway }: GatewayFormDrawerBodyProps) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const isEdit = editingGateway !== null;
  const [name, setName] = useState(editingGateway?.name ?? '');
  const [rawConfig, setRawConfig] = useState('');
  const [showBuilder, setShowBuilder] = useState(!editingGateway);
  const [formError, setFormError] = useState<string | null>(null);

  const isDirty = isEdit
    ? name.trim() !== (editingGateway?.name ?? '') || rawConfig.trim().length > 0
    : name.trim().length > 0 || rawConfig.trim().length > 0;

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (isEdit && editingGateway) {
        return gatewaysApi.patch(editingGateway.id, {
          name: name.trim() || undefined,
          raw_config: rawConfig.trim() || undefined,
        });
      }
      return gatewaysApi.create({
        name: name.trim() || undefined,
        raw_config: rawConfig.trim(),
      });
    },
    onSuccess: (gw) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.gateways.all() });
      toast({
        severity: 'success',
        title: isEdit ? `Gateway ${gw.name} updated` : `Gateway ${gw.name} created`,
        description: `${gw.protocol.toUpperCase()} · ${gw.summary?.host ?? ''}:${gw.summary?.port ?? ''}`,
      });
      onOpenChange(false);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setFormError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setFormError(err instanceof Error ? err.message : 'Failed to save gateway.');
      }
    },
  });

  const handleSubmit = () => {
    if (!isEdit && !rawConfig.trim()) {
      setFormError('Proxy URI or WireGuard INI configuration is required.');
      return;
    }
    if (isEdit && !name.trim() && !rawConfig.trim()) {
      setFormError('Provide a new name or replacement raw configuration.');
      return;
    }
    setFormError(null);
    saveMutation.mutate();
  };

  const handleGeneratedRaw = (raw: string, protocol: UpstreamProtocol) => {
    setRawConfig(raw);
    setFormError(null);
    toast({
      severity: 'info',
      title: `Built ${protocol.toUpperCase()} config`,
      description: 'Review the raw payload below before saving.',
    });
  };

  return (
    <SlideOverInspector
      open
      onOpenChange={onOpenChange}
      width={520}
      title={isEdit ? `Edit Gateway · ${editingGateway.name}` : 'Add External Gateway'}
      subtitle={
        isEdit
          ? 'Encrypted credentials stay unchanged unless replacement raw_config is provided'
          : 'Supports VLESS, Shadowsocks, VMess, Trojan, WireGuard, SOCKS5, and HTTP(S)'
      }
      dirty={isDirty}
      footer={
        <>
          <Button variant="secondary" size="md" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" size="md" loading={saveMutation.isPending} onClick={handleSubmit}>
            {isEdit ? 'Save Gateway' : 'Create Gateway'}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        {isEdit && editingGateway ? (
          <div className="flex flex-wrap items-center gap-2 rounded-[12px] border border-white/8 bg-[#111118] px-3.5 py-2.5">
            <IngressProtocolBadge protocol={editingGateway.protocol} />
            <span translate="no" className="type-mono-sm text-[#F8FAFC]">
              {editingGateway.summary?.host ?? '—'}:{editingGateway.summary?.port ?? '—'}
            </span>
            {editingGateway.summary?.sni ? (
              <span translate="no" className="type-mono-sm text-[#8B8FA3]">
                SNI {editingGateway.summary.sni}
              </span>
            ) : null}
          </div>
        ) : null}

        <FormField
          id="gw-name"
          label="Display Name"
          optional
          helperText="Derived from URI fragment or protocol/host if omitted."
        >
          <TextInput
            id="gw-name"
            placeholder="eu-upstream-01"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </FormField>

        <div className="flex items-center justify-between">
          <span className="type-header text-[#8B8FA3]">Ingress Configuration</span>
          <Button variant="ghost" size="sm" onClick={() => setShowBuilder((prev) => !prev)}>
            {showBuilder ? 'Hide Guided Builder' : 'Open Guided Builder'}
          </Button>
        </div>

        {showBuilder ? (
          <IngressConfigForm
            initialProtocol={editingGateway?.protocol ?? 'vless'}
            onGenerateRawConfig={handleGeneratedRaw}
          />
        ) : null}

        <FormField
          id="gw-raw-config"
          label={isEdit ? 'Replacement Raw Proxy URI or WireGuard INI' : 'Raw Proxy URI or WireGuard INI'}
          required={!isEdit}
          optional={isEdit}
          helperText="Private/loopback/cluster IPs, nested proxy keys, and allowInsecure=1 are blocked fail-closed (400)."
        >
          <Textarea
            id="gw-raw-config"
            monospace
            rows={5}
            spellCheck={false}
            placeholder={
              isEdit
                ? 'Leave blank to keep existing encrypted upstream credentials...'
                : 'vless://uuid@198.51.100.40:443?type=xhttp&security=tls&sni=up.example.com'
            }
            value={rawConfig}
            onChange={(e) => {
              setRawConfig(e.target.value);
              if (formError) setFormError(null);
            }}
          />
        </FormField>
      </div>
    </SlideOverInspector>
  );
}

export function GatewayFormDrawer({ open, onOpenChange, editingGateway }: GatewayFormDrawerProps) {
  if (!open) return null;
  return (
    <GatewayFormDrawerBody
      key={editingGateway ? `edit-${editingGateway.id}` : 'create'}
      onOpenChange={onOpenChange}
      editingGateway={editingGateway}
    />
  );
}
