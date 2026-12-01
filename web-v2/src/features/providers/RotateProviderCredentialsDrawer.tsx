import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { nodesApi, providersApi, queryKeys } from '../../api/queries';
import type { NodeDTO, PatchNodeRequest, ProviderDTO, ProviderDescriptorDTO } from '../../api/types';
import { Rollback, StatusOk } from '../../components/icons';
import {
  Button,
  FormField,
  InlineAlertBanner,
  SecretInput,
  Select,
  SlideOverInspector,
  StatusBadge,
  TextInput,
  useToast,
} from '../../components/ui';
import { cn } from '../../lib/cn';

export interface RotateProviderCredentialsDrawerProps {
  provider: ProviderDTO | null;
  onClose: () => void;
}

type WizardStep = 1 | 2 | 3;

interface RebindNodeTask {
  nodeId: number;
  nodeName: string;
  usesIp: boolean;
  usesDns: boolean;
  metaKeys: string[];
  status: 'pending' | 'rebinding' | 'bound' | 'failed';
  error?: string;
}

function buildDefaultFields(descriptor: ProviderDescriptorDTO | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  if (!descriptor) return out;
  for (const f of descriptor.fields) {
    if (f.type === 'select' && f.options && f.options.length > 0) {
      out[f.key] = f.options[0]!;
    } else {
      out[f.key] = '';
    }
  }
  return out;
}

function RotateProviderCredentialsBody({
  provider,
  onClose,
}: {
  provider: ProviderDTO;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [step, setStep] = useState<WizardStep>(1);
  const [replacementName, setReplacementName] = useState(`${provider.name}-rotated`);
  const [configValues, setConfigValues] = useState<Record<string, string>>({});
  const [newProvider, setNewProvider] = useState<ProviderDTO | null>(null);
  const [rebindTasks, setRebindTasks] = useState<RebindNodeTask[]>([]);
  const [rebindingActive, setRebindingActive] = useState(false);
  const [retired, setRetired] = useState(false);
  const [stepError, setStepError] = useState<string | null>(null);

  const catalogQuery = useQuery({
    queryKey: queryKeys.providers.catalog(),
    queryFn: () => providersApi.catalog(),
  });

  const nodesQuery = useQuery({
    queryKey: queryKeys.nodes.list(undefined),
    queryFn: () => nodesApi.list(),
  });

  const descriptor = useMemo(
    () => (catalogQuery.data?.items ?? []).find((d) => d.kind === provider.kind),
    [catalogQuery.data, provider.kind],
  );

  const effectiveConfigValues = useMemo(
    () => ({
      ...buildDefaultFields(descriptor),
      ...configValues,
    }),
    [descriptor, configValues],
  );

  const affectedNodesSnapshot = useMemo<NodeDTO[]>(() => {
    return (nodesQuery.data?.items ?? []).filter(
      (n) => n.ip_provider_id === provider.id || n.dns_provider_id === provider.id,
    );
  }, [nodesQuery.data, provider.id]);

  const createReplacementMutation = useMutation({
    mutationFn: () => {
      const config: Record<string, string> = {};
      for (const [k, v] of Object.entries(effectiveConfigValues)) {
        const trimmed = v.trim();
        if (trimmed) config[k] = trimmed;
      }
      return providersApi.create({
        name: replacementName.trim(),
        kind: provider.kind,
        config,
      });
    },
    onSuccess: (created) => {
      setStepError(null);
      setNewProvider(created);
      const tasks: RebindNodeTask[] = affectedNodesSnapshot.map((n) => ({
        nodeId: n.id,
        nodeName: n.name,
        usesIp: n.ip_provider_id === provider.id,
        usesDns: n.dns_provider_id === provider.id,
        metaKeys: [
          ...(n.ip_provider_id === provider.id ? Object.keys(n.ip_provider_meta ?? {}) : []),
          ...(n.dns_provider_id === provider.id ? Object.keys(n.dns_provider_meta ?? {}) : []),
        ],
        status: 'pending',
      }));
      setRebindTasks(tasks);
      setStep(2);
      void queryClient.invalidateQueries({ queryKey: queryKeys.providers.list() });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setStepError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setStepError(err instanceof Error ? err.message : 'Failed to create replacement provider.');
      }
    },
  });

  const handleStep1Submit = () => {
    if (!replacementName.trim()) {
      setStepError('Replacement provider name is required.');
      return;
    }
    if (replacementName.trim() === provider.name) {
      setStepError('Replacement provider name must differ from the legacy provider name.');
      return;
    }
    if (descriptor) {
      for (const field of descriptor.fields) {
        if (field.required && !(effectiveConfigValues[field.key] ?? '').trim()) {
          setStepError(`${field.label} is required.`);
          return;
        }
      }
    }
    setStepError(null);
    createReplacementMutation.mutate();
  };

  const runSequentialRebind = async () => {
    if (!newProvider) return;
    setStepError(null);
    setRebindingActive(true);

    const snapshotTasks = [...rebindTasks];
    let halted = false;

    for (let i = 0; i < snapshotTasks.length; i += 1) {
      const task = snapshotTasks[i]!;
      if (task.status === 'bound') continue;

      setRebindTasks((prev) =>
        prev.map((item) =>
          item.nodeId === task.nodeId ? { ...item, status: 'rebinding', error: undefined } : item,
        ),
      );

      const patch: PatchNodeRequest = {};
      if (task.usesIp) patch.ip_provider_id = newProvider.id;
      if (task.usesDns) patch.dns_provider_id = newProvider.id;

      try {
        await nodesApi.patch(task.nodeId, patch);
        setRebindTasks((prev) =>
          prev.map((item) => (item.nodeId === task.nodeId ? { ...item, status: 'bound' } : item)),
        );
      } catch (err) {
        const msg =
          err instanceof ApiError
            ? `${err.code}: ${err.error}`
            : err instanceof Error
              ? err.message
              : 'Rebind failed';
        setRebindTasks((prev) =>
          prev.map((item) =>
            item.nodeId === task.nodeId ? { ...item, status: 'failed', error: msg } : item,
          ),
        );
        setStepError(
          `Rebind halted on node "${task.nodeName}": ${msg}. Legacy provider deletion remains locked until all nodes are rebound.`,
        );
        halted = true;
        break;
      }
    }

    setRebindingActive(false);
    void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });

    if (!halted) {
      setStep(3);
    }
  };

  const retireMutation = useMutation({
    mutationFn: () => providersApi.remove(provider.id),
    onSuccess: () => {
      setStepError(null);
      setRetired(true);
      void queryClient.invalidateQueries({ queryKey: queryKeys.providers.list() });
      void queryClient.invalidateQueries({ queryKey: queryKeys.nodes.all() });
      toast({
        severity: 'success',
        title: 'Provider credentials rotated',
        description: `Replacement "${newProvider?.name}" active; legacy "${provider.name}" retired.`,
      });
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setStepError(`${err.code} (${err.status}): ${err.error}`);
      } else {
        setStepError(err instanceof Error ? err.message : 'Failed to delete legacy provider.');
      }
    },
  });

  const allRebound = rebindTasks.every((t) => t.status === 'bound');
  const hasFailedRebind = rebindTasks.some((t) => t.status === 'failed');

  return (
    <SlideOverInspector
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      width={520}
      title={`Rotate Credentials · ${provider.name}`}
      subtitle="3-step zero-downtime replacement: Create -> Rebind Nodes -> Retire Legacy"
      dirty={step > 1 && !retired}
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <Button variant="secondary" size="md" onClick={onClose}>
            {retired ? 'Done' : 'Cancel'}
          </Button>

          {step === 1 ? (
            <Button
              variant="primary"
              size="md"
              loading={createReplacementMutation.isPending}
              onClick={handleStep1Submit}
            >
              Step 1: Create Replacement
            </Button>
          ) : step === 2 ? (
            <div className="flex items-center gap-2">
              {rebindTasks.length === 0 || allRebound ? (
                <Button variant="primary" size="md" onClick={() => setStep(3)}>
                  Continue to Step 3
                </Button>
              ) : (
                <Button
                  variant="primary"
                  size="md"
                  loading={rebindingActive}
                  onClick={() => void runSequentialRebind()}
                >
                  {hasFailedRebind ? 'Retry Remaining Nodes' : `Rebind ${rebindTasks.length} Node(s)`}
                </Button>
              )}
            </div>
          ) : !retired ? (
            <Button
              variant="danger"
              size="md"
              disabled={!allRebound || !newProvider}
              loading={retireMutation.isPending}
              onClick={() => retireMutation.mutate()}
            >
              Step 3: Retire Legacy Provider
            </Button>
          ) : null}
        </div>
      }
    >
      <div className="flex flex-col gap-5">
        <div className="grid grid-cols-3 gap-2">
          {(
            [
              { n: 1, label: '1. Replacement' },
              { n: 2, label: '2. Rebind Nodes' },
              { n: 3, label: '3. Retire Old' },
            ] as const
          ).map((item) => {
            const active = step === item.n;
            const complete = step > item.n || (item.n === 3 && retired);
            return (
              <div
                key={item.n}
                className={cn(
                  'flex items-center justify-center rounded-full border px-2.5 py-1.5 text-[0.75rem] font-medium',
                  active
                    ? 'waygate-pill-active border-[#9D86FF]/45 text-[#F8FAFC]'
                    : complete
                      ? 'border-[#34D399]/35 bg-[#102C26] text-[#34D399]'
                      : 'border-white/8 bg-[#0D0D14] text-[#8B8FA3]',
                )}
              >
                {item.label}
              </div>
            );
          })}
        </div>

        {stepError ? <InlineAlertBanner severity="error" message={stepError} /> : null}

        {step === 1 ? (
          <div className="flex flex-col gap-4">
            <div className="rounded-[12px] border border-white/8 bg-[#111118] p-3.5">
              <p className="type-meta text-[#A0A4B8]">
                Locked kind:{' '}
                <span translate="no" className="mono text-[#F8FAFC]">
                  {provider.kind}
                </span>{' '}
                ({provider.category.toUpperCase()}) · {affectedNodesSnapshot.length} node(s) currently bound.
              </p>
            </div>

            <FormField id="rot-prov-name" label="Replacement Provider Name" required>
              <TextInput
                id="rot-prov-name"
                monospace
                value={replacementName}
                onChange={(e) => setReplacementName(e.target.value)}
              />
            </FormField>

            {descriptor?.fields.map((field) => {
              const id = `rot-field-${field.key}`;
              const val = effectiveConfigValues[field.key] ?? '';
              if (field.type === 'select' && field.options) {
                return (
                  <FormField key={field.key} id={id} label={field.label} required={field.required}>
                    <Select
                      id={id}
                      value={val}
                      onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
                    >
                      {field.options.map((opt) => (
                        <option key={opt} value={opt}>
                          {opt}
                        </option>
                      ))}
                    </Select>
                  </FormField>
                );
              }
              if (field.type === 'password' || field.secret) {
                return (
                  <FormField key={field.key} id={id} label={field.label} required={field.required}>
                    <SecretInput
                      id={id}
                      placeholder={field.placeholder}
                      value={val}
                      onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
                    />
                  </FormField>
                );
              }
              return (
                <FormField key={field.key} id={id} label={field.label} required={field.required}>
                  <TextInput
                    id={id}
                    monospace
                    placeholder={field.placeholder}
                    value={val}
                    onChange={(e) => setConfigValues((prev) => ({ ...prev, [field.key]: e.target.value }))}
                  />
                </FormField>
              );
            })}
          </div>
        ) : step === 2 ? (
          <div className="flex flex-col gap-3">
            <div className="rounded-[12px] border border-[#34D399]/30 bg-[#102C26] px-3.5 py-2.5">
              <p className="type-table text-[#F8FAFC]">
                Replacement created: <span className="mono">{newProvider?.name}</span> (#{newProvider?.id})
              </p>
              <p className="type-meta text-[#A0A4B8]">
                Rebinding updates only provider IDs; existing per-node metadata keys are preserved
                automatically.
              </p>
            </div>

            {rebindTasks.length === 0 ? (
              <div className="rounded-[12px] border border-white/8 bg-[#111118] p-4">
                <p className="type-body text-[#A0A4B8]">
                  Zero nodes reference legacy provider <span className="mono">{provider.name}</span>. You can
                  proceed directly to retire it.
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-2">
                {rebindTasks.map((task) => (
                  <div
                    key={task.nodeId}
                    className="flex flex-col gap-1.5 rounded-[12px] border border-white/8 bg-[#111118] p-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span translate="no" className="type-mono-sm text-[#F8FAFC]">
                          {task.nodeName}
                        </span>
                        <span className="type-meta text-[#8B8FA3]">
                          (
                          {[task.usesIp ? 'ip_provider' : null, task.usesDns ? 'dns_provider' : null]
                            .filter(Boolean)
                            .join(' & ')}
                          )
                        </span>
                      </div>
                      <StatusBadge
                        tone={
                          task.status === 'bound'
                            ? 'ok'
                            : task.status === 'failed'
                              ? 'crit'
                              : task.status === 'rebinding'
                                ? 'violet'
                                : 'muted'
                        }
                        label={
                          task.status === 'bound'
                            ? 'Rebound'
                            : task.status === 'failed'
                              ? 'Failed'
                              : task.status === 'rebinding'
                                ? 'Rebinding...'
                                : 'Pending'
                        }
                        size="sm"
                      />
                    </div>
                    {task.metaKeys.length > 0 ? (
                      <p className="type-mono-sm text-[#8B8FA3]">
                        Preserved meta: {task.metaKeys.join(', ')}
                      </p>
                    ) : null}
                    {task.error ? <p className="type-meta text-[#F87171]">{task.error}</p> : null}
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-4">
            {retired ? (
              <div className="flex flex-col items-center gap-2 rounded-[16px] border border-[#34D399]/35 bg-[#102C26] p-6 text-center">
                <StatusOk size={28} className="text-[#34D399]" />
                <h3 className="type-heading text-[#F8FAFC]">Credential Rotation Complete</h3>
                <p className="type-body text-[#A0A4B8]">
                  Legacy provider <span className="mono">{provider.name}</span> was retired cleanly. All{' '}
                  {rebindTasks.length} bound node(s) now point to{' '}
                  <span className="mono text-[#F8FAFC]">{newProvider?.name}</span>.
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-3 rounded-[16px] border border-white/8 bg-[#111118] p-4">
                <div className="flex items-center gap-2 text-[#34D399]">
                  <Rollback size={16} />
                  <span className="type-table text-[#F8FAFC]">All Nodes Safely Rebound</span>
                </div>
                <p className="type-body text-[#A0A4B8]">
                  {rebindTasks.length} node(s) now use replacement provider{' '}
                  <span className="mono text-[#F8FAFC]">{newProvider?.name}</span>. You can now permanently
                  delete legacy provider <span className="mono text-[#F8FAFC]">{provider.name}</span>.
                </p>
              </div>
            )}
          </div>
        )}
      </div>
    </SlideOverInspector>
  );
}

export function RotateProviderCredentialsDrawer({ provider, onClose }: RotateProviderCredentialsDrawerProps) {
  if (!provider) return null;
  return <RotateProviderCredentialsBody key={provider.id} provider={provider} onClose={onClose} />;
}
