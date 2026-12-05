import type { NodeDTO, PatchNodeRequest, ProviderDTO } from '@/api/types';
import { cn } from '@/common/cn';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  PillLabel,
  Rollback,
  StatusBadge,
  StatusOk,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useRotateProviderCredentials } from '../hooks/useRotateProviderCredentials';
import { ProviderFieldInput } from './ProviderFieldInput';

export interface RotateProviderCredentialsDrawerProps {
  provider: ProviderDTO | null;
  nodes?: readonly NodeDTO[];
  onRebindNode: (nodeId: number, patch: PatchNodeRequest) => Promise<unknown>;
  onNodesRebound?: () => void;
  onClose: () => void;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function RotateProviderCredentialsBody({
  provider,
  nodes,
  onRebindNode,
  onNodesRebound,
  onClose,
}: {
  provider: ProviderDTO;
  nodes: readonly NodeDTO[];
  onRebindNode: (nodeId: number, patch: PatchNodeRequest) => Promise<unknown>;
  onNodesRebound?: () => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const wizard = useRotateProviderCredentials({
    provider,
    nodes,
    onRebindNode,
    onNodesRebound,
  });

  const stepItems = [
    { n: 1 as const, label: t('providers.step1Label') },
    { n: 2 as const, label: t('providers.step2Label') },
    { n: 3 as const, label: t('providers.step3Label') },
  ];

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      size="md"
      title={t('providers.rotateTitle', { name: provider.name })}
      description={t('providers.rotateSubtitle')}
      dirty={wizard.step > 1 && !wizard.retired}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      footer={({ requestClose }) => (
        <div className="flex w-full items-center justify-between gap-2">
          <Button variant="secondary" size="md" onClick={requestClose}>
            {wizard.retired ? t('providers.done') : t('common.cancel')}
          </Button>

          {wizard.step === 1 ? (
            <Button
              variant="primary"
              size="md"
              loading={wizard.isCreatingReplacement}
              onClick={wizard.handleStep1Submit}
            >
              {t('providers.step1Submit')}
            </Button>
          ) : wizard.step === 2 ? (
            <div className="flex items-center gap-2">
              {wizard.rebindTasks.length === 0 || wizard.allRebound ? (
                <Button variant="primary" size="md" onClick={() => wizard.setStep(3)}>
                  {t('providers.step2Continue')}
                </Button>
              ) : (
                <Button
                  variant="primary"
                  size="md"
                  loading={wizard.rebindingActive}
                  onClick={() => void wizard.runSequentialRebind()}
                >
                  {wizard.hasFailedRebind
                    ? t('providers.step2Retry')
                    : t('providers.step2Rebind', { count: wizard.rebindTasks.length })}
                </Button>
              )}
            </div>
          ) : !wizard.retired ? (
            <Button
              variant="danger"
              size="md"
              disabled={!wizard.allRebound || !wizard.newProvider}
              loading={wizard.isRetiring}
              onClick={wizard.retireLegacy}
            >
              {t('providers.step3Submit')}
            </Button>
          ) : null}
        </div>
      )}
    >
      <div className="flex flex-col gap-5">
        <div className="grid grid-cols-3 gap-2">
          {stepItems.map((item) => {
            const active = wizard.step === item.n;
            const complete = wizard.step > item.n || (item.n === 3 && wizard.retired);
            return (
              <div
                key={item.n}
                className={cn(
                  'waygate-pill flex h-7 items-center justify-center rounded-full border px-2.5 text-[0.75rem] leading-none font-medium',
                  active
                    ? 'waygate-pill-active border-accent-signal/45 text-fg'
                    : complete
                      ? 'border-ok/35 bg-ok-tint text-ok'
                      : 'border-line-hairline bg-input text-fg-muted',
                )}
              >
                <PillLabel>{item.label}</PillLabel>
              </div>
            );
          })}
        </div>

        {wizard.stepError ? <InlineAlertBanner severity="error" message={wizard.stepError} /> : null}

        {wizard.step === 1 ? (
          <form
            className="flex flex-col gap-4"
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              wizard.handleStep1Submit();
            }}
          >
            <div className="rounded-md border border-line-hairline bg-surface p-3.5">
              <p className="type-meta text-fg-secondary">
                {t('providers.lockedKindPrefix')}{' '}
                <span translate="no" className="mono text-fg">
                  {provider.kind}
                </span>{' '}
                {t('providers.lockedKindBoundSummary', {
                  category: provider.category.toUpperCase(),
                  count: wizard.affectedNodesSnapshot.length,
                })}
              </p>
            </div>

            <wizard.form.Field name="replacementName">
              {(field) => {
                const error = firstErrorString(field.state.meta.errors);
                return (
                  <FormField
                    id="rot-prov-name"
                    label={t('providers.replacementNameLabel')}
                    required
                    error={error}
                  >
                    <TextInput
                      id="rot-prov-name"
                      monospace
                      hasError={Boolean(error)}
                      value={field.state.value}
                      onChange={(e) => {
                        field.handleChange(e.target.value);
                        if (field.state.meta.errorMap.onSubmit) {
                          field.setMeta((prev) => ({
                            ...prev,
                            errorMap: { ...prev.errorMap, onSubmit: undefined },
                          }));
                        }
                        wizard.clearStepError();
                      }}
                    />
                  </FormField>
                );
              }}
            </wizard.form.Field>

            {wizard.descriptor?.fields.map((field) => (
              <ProviderFieldInput
                key={field.key}
                field={field}
                idPrefix="rot-field"
                value={wizard.effectiveConfigValues[field.key] ?? ''}
                onChange={(val) => wizard.setFieldValue(field.key, val)}
              />
            ))}
          </form>
        ) : wizard.step === 2 ? (
          <div className="flex flex-col gap-3">
            <div className="rounded-md border border-ok/30 bg-ok-tint px-3.5 py-2.5">
              <p className="type-table text-fg">
                {t('providers.replacementCreatedPrefix')}{' '}
                <span className="mono">{wizard.newProvider?.name}</span> (#{wizard.newProvider?.id})
              </p>
              <p className="type-meta text-fg-secondary">{t('providers.rebindPreservesMetaHint')}</p>
            </div>

            {wizard.rebindTasks.length === 0 ? (
              <div className="rounded-md border border-line-hairline bg-surface p-4">
                <p className="type-body text-fg-secondary">
                  {t('providers.zeroBoundNodesNotice', { name: provider.name })}
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-2">
                {wizard.rebindTasks.map((task) => (
                  <div
                    key={task.nodeId}
                    className="flex flex-col gap-1.5 rounded-md border border-line-hairline bg-surface p-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <span translate="no" className="type-mono-sm text-fg">
                          {task.nodeName}
                        </span>
                        <span className="type-meta text-fg-muted">
                          (
                          {[
                            task.usesIp ? t('providers.rebindRoleIp') : null,
                            task.usesDns ? t('providers.rebindRoleDns') : null,
                          ]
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
                            ? t('providers.rebindStatusBound')
                            : task.status === 'failed'
                              ? t('providers.rebindStatusFailed')
                              : task.status === 'rebinding'
                                ? t('providers.rebindStatusRebinding')
                                : t('providers.rebindStatusPending')
                        }
                        size="sm"
                      />
                    </div>
                    {task.metaKeys.length > 0 ? (
                      <p className="type-mono-sm text-fg-muted">
                        {t('providers.preservedMeta', { keys: task.metaKeys.join(', ') })}
                      </p>
                    ) : null}
                    {task.error ? <p className="type-meta text-crit">{task.error}</p> : null}
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : (
          <div className="flex flex-col gap-4">
            {wizard.retired ? (
              <div className="flex flex-col items-center gap-2 rounded-lg border border-ok/35 bg-ok-tint p-6 text-center">
                <StatusOk size={28} className="text-ok" />
                <h3 className="type-heading text-fg">{t('providers.rotationCompleteTitle')}</h3>
                <p className="type-body text-fg-secondary">
                  {t('providers.rotationCompleteBody', {
                    legacy: provider.name,
                    count: wizard.rebindTasks.length,
                    replacement: wizard.newProvider?.name ?? '',
                  })}
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4">
                <div className="flex items-center gap-2 text-ok">
                  <Rollback size={16} />
                  <span className="type-table text-fg">{t('providers.allNodesReboundTitle')}</span>
                </div>
                <p className="type-body text-fg-secondary">
                  {t('providers.allNodesReboundBody', {
                    count: wizard.rebindTasks.length,
                    replacement: wizard.newProvider?.name ?? '',
                    legacy: provider.name,
                  })}
                </p>
              </div>
            )}
          </div>
        )}
      </div>
    </Dialog>
  );
}

export function RotateProviderCredentialsDrawer({
  provider,
  nodes = [],
  onRebindNode,
  onNodesRebound,
  onClose,
}: RotateProviderCredentialsDrawerProps) {
  if (!provider) return null;
  return (
    <RotateProviderCredentialsBody
      key={provider.id}
      provider={provider}
      nodes={nodes}
      onRebindNode={onRebindNode}
      onNodesRebound={onNodesRebound}
      onClose={onClose}
    />
  );
}
