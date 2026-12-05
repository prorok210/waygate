import type { GatewayDTO, NodeDTO, ProbeResultDTO } from '@/api/types';
import {
  Button,
  Dialog,
  FormField,
  InlineAlertBanner,
  Probe,
  SegmentedControl,
  StatusBadge,
  TextInput,
  Textarea,
} from '@/common/ui';
import type { SegmentedOption } from '@/common/ui';
import { useI18n } from '@/i18n';
import { type GatewayFormMode, useGatewayForm } from '../hooks/useGatewayForm';
import { IngressConfigForm } from './IngressConfigForm';
import { IngressProtocolBadge } from './IngressProtocolBadge';

export interface GatewayFormDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
  enabledNodes?: readonly NodeDTO[];
  nodesReady?: boolean;
  probeNodeLabel?: string;
  initialMode?: GatewayFormMode;
  initialRawConfig?: string;
  initialProbeResult?: ProbeResultDTO | null;
  initialProbeError?: string | null;
}

interface GatewayFormDrawerBodyProps {
  onOpenChange: (open: boolean) => void;
  editingGateway: GatewayDTO | null;
  enabledNodes?: readonly NodeDTO[];
  nodesReady?: boolean;
  probeNodeLabel?: string;
  initialMode?: GatewayFormMode;
  initialRawConfig?: string;
  initialProbeResult?: ProbeResultDTO | null;
  initialProbeError?: string | null;
}

function firstErrorString(errors: readonly unknown[]): string | undefined {
  const first = errors[0];
  return typeof first === 'string' && first.length > 0 ? first : undefined;
}

function GatewayFormDrawerBody({
  onOpenChange,
  editingGateway,
  enabledNodes,
  nodesReady,
  probeNodeLabel,
  initialMode,
  initialRawConfig,
  initialProbeResult,
  initialProbeError,
}: GatewayFormDrawerBodyProps) {
  const { t } = useI18n();
  const {
    form,
    isEdit,
    isDirty,
    mode,
    setMode,
    builderState,
    builderError,
    setBuilderError,
    syncNotice,
    handleBuilderChange,
    handleRawConfigChanged,
    formError,
    clearApiError,
    isPending,
    isProbing,
    probeResult,
    probeError,
    handleGeneratedRaw,
    handleProbe,
    handleSubmit,
  } = useGatewayForm({
    editingGateway,
    onOpenChange,
    enabledNodes,
    nodesReady,
    initialMode,
    initialRawConfig,
    initialProbeResult,
    initialProbeError,
  });

  const modeOptions: readonly SegmentedOption<GatewayFormMode>[] = [
    { value: 'uri', label: t('gateways.modeUri') },
    { value: 'manual', label: t('gateways.modeManual') },
  ];

  const probeFailureMessage =
    probeError ??
    (probeResult && !probeResult.ok
      ? probeResult.rtt_ms > 0
        ? t('gateways.probeFailedMeta', {
            rtt: probeResult.rtt_ms,
            error: probeResult.error || t('gateways.probeErrorFallback'),
          })
        : probeResult.error || t('gateways.probeErrorFallback')
      : null);

  return (
    <Dialog
      open
      onOpenChange={onOpenChange}
      size="md"
      title={
        isEdit && editingGateway
          ? t('gateways.formEditTitle', { name: editingGateway.name })
          : t('gateways.formCreateTitle')
      }
      description={isEdit ? t('gateways.formEditSubtitle') : t('gateways.formCreateSubtitle')}
      dirty={isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.close')}
      footer={({ requestClose }) => (
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button
            type="button"
            variant="secondary"
            size="md"
            leftIcon={<Probe size={14} />}
            loading={isProbing}
            disabled={isPending}
            onClick={handleProbe}
          >
            {isProbing ? t('gateways.probing') : t('gateways.probe')}
          </Button>
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button variant="secondary" size="md" onClick={requestClose}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="primary"
              size="md"
              loading={isPending}
              disabled={isProbing}
              onClick={handleSubmit}
            >
              {isEdit ? t('gateways.saveSubmit') : t('gateways.createSubmit')}
            </Button>
          </div>
        </div>
      )}
    >
      <form
        className="flex flex-col gap-4"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          handleSubmit();
        }}
      >
        {formError ? <InlineAlertBanner severity="error" message={formError} /> : null}

        {isEdit && editingGateway ? (
          <div className="flex flex-wrap items-center gap-2 rounded-md border border-line-hairline bg-surface px-3.5 py-2.5">
            <IngressProtocolBadge protocol={editingGateway.protocol} />
            <span translate="no" className="type-mono-sm text-fg">
              {editingGateway.summary?.host ?? '—'}:{editingGateway.summary?.port ?? '—'}
            </span>
            {editingGateway.summary?.sni ? (
              <span translate="no" className="type-mono-sm text-fg-muted">
                {t('gateways.sniPrefix', { sni: editingGateway.summary.sni })}
              </span>
            ) : null}
          </div>
        ) : null}

        <form.Field name="name">
          {(field) => (
            <FormField
              id="gw-name"
              label={t('gateways.displayNameLabel')}
              optional
              optionalLabel={t('common.optional')}
              helperText={t('gateways.displayNameHelper')}
            >
              <TextInput
                id="gw-name"
                placeholder={t('gateways.displayNamePlaceholder')}
                value={field.state.value}
                onChange={(e) => {
                  field.handleChange(e.target.value);
                  clearApiError();
                }}
              />
            </FormField>
          )}
        </form.Field>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="type-header text-fg-muted">{t('gateways.ingressSectionTitle')}</span>
          <SegmentedControl
            size="sm"
            aria-label={t('gateways.modeAria')}
            value={mode}
            onValueChange={setMode}
            options={modeOptions}
          />
        </div>

        {mode === 'manual' ? (
          <div className="flex flex-col gap-3">
            {syncNotice ? <InlineAlertBanner severity="info" message={syncNotice} /> : null}
            <IngressConfigForm
              initialProtocol={editingGateway?.protocol ?? 'vless'}
              value={builderState}
              onChange={handleBuilderChange}
              externalError={builderError}
              onValidationError={setBuilderError}
              onGenerateRawConfig={handleGeneratedRaw}
            />
          </div>
        ) : (
          <form.Field name="rawConfig">
            {(field) => {
              const error = firstErrorString(field.state.meta.errors);
              return (
                <FormField
                  id="gw-raw-config"
                  label={isEdit ? t('gateways.rawConfigEditLabel') : t('gateways.rawConfigLabel')}
                  required={!isEdit}
                  optional={isEdit}
                  optionalLabel={t('common.optional')}
                  helperText={t('gateways.rawConfigHelper')}
                  error={error}
                >
                  <Textarea
                    id="gw-raw-config"
                    monospace
                    rows={5}
                    spellCheck={false}
                    hasError={Boolean(error)}
                    placeholder={
                      isEdit ? t('gateways.rawConfigEditPlaceholder') : t('gateways.rawConfigPlaceholder')
                    }
                    value={field.state.value}
                    onChange={(e) => {
                      field.handleChange(e.target.value);
                      handleRawConfigChanged();
                    }}
                  />
                </FormField>
              );
            }}
          </form.Field>
        )}

        {probeResult?.ok ? (
          <div
            data-testid="gateway-probe-result"
            role="status"
            className="flex flex-col gap-1.5 rounded-md border border-ok/35 bg-ok-tint/35 px-3.5 py-2.5"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <StatusBadge variant="up" label={t('gateways.probeSucceeded')} size="sm" />
                <span translate="no" className="type-mono-sm text-fg">
                  {probeResult.rtt_ms} ms
                </span>
              </div>
              {probeResult.egress_ip ? (
                <span translate="no" className="type-mono-sm text-fg-secondary">
                  {t('gateways.egressIpLabel', { ip: probeResult.egress_ip })}
                </span>
              ) : null}
            </div>
            {probeNodeLabel ? (
              <span className="type-meta text-fg-muted">
                {t('gateways.probeResultNodeHint', { node: probeNodeLabel })}
              </span>
            ) : null}
          </div>
        ) : null}

        {probeFailureMessage ? (
          <div data-testid="gateway-probe-error">
            <InlineAlertBanner
              severity="error"
              title={t('gateways.probeFailed')}
              message={probeFailureMessage}
            />
          </div>
        ) : null}
      </form>
    </Dialog>
  );
}

export function GatewayFormDrawer({
  open,
  onOpenChange,
  editingGateway,
  enabledNodes,
  nodesReady,
  probeNodeLabel,
  initialMode,
  initialRawConfig,
  initialProbeResult,
  initialProbeError,
}: GatewayFormDrawerProps) {
  if (!open) return null;
  return (
    <GatewayFormDrawerBody
      key={editingGateway ? `edit-${editingGateway.id}` : `create-${initialMode ?? 'uri'}`}
      onOpenChange={onOpenChange}
      editingGateway={editingGateway}
      enabledNodes={enabledNodes}
      nodesReady={nodesReady}
      probeNodeLabel={probeNodeLabel}
      initialMode={initialMode}
      initialRawConfig={initialRawConfig}
      initialProbeResult={initialProbeResult}
      initialProbeError={initialProbeError}
    />
  );
}
