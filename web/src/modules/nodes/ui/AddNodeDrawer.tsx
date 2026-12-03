import type { NodeDTO } from '@/api/types';
import {
  Button,
  CoreHaproxy,
  CoreXray,
  Dialog,
  FormField,
  InlineAlertBanner,
  Select,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import { useAddNodeForm } from '../hooks/useAddNodeForm';
import { AddNodeXraySection } from './AddNodeXraySection';
import { KeyValueMetaEditor } from './KeyValueMetaEditor';

export interface AddNodeDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (node: NodeDTO) => void;
}

export function AddNodeDrawer({ open, onOpenChange, onCreated }: AddNodeDrawerProps) {
  const { t } = useI18n();
  const form = useAddNodeForm({ open, onOpenChange, onCreated });
  const { fields, errors } = form;

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) form.resetForm();
        onOpenChange(next);
      }}
      size="lg"
      title={t('nodes.addDrawer.title')}
      description={t('nodes.addDrawer.subtitle')}
      dirty={form.isDirty}
      dirtyMessage={t('common.unsavedChanges')}
      keepEditingLabel={t('common.keepEditing')}
      discardLabel={t('common.discardChanges')}
      closeLabel={t('common.dialog.closeAria')}
      footer={({ requestClose }) => (
        <>
          <Button variant="secondary" size="md" onClick={requestClose}>
            {t('nodes.dialogs.cancel')}
          </Button>
          <Button variant="primary" size="md" loading={form.isSubmitting} onClick={form.handleSubmit}>
            {t('nodes.addDrawer.createNode')}
          </Button>
        </>
      )}
    >
      <form
        className="flex flex-col gap-5"
        noValidate
        onSubmit={(e) => {
          e.preventDefault();
          form.handleSubmit();
        }}
      >
        {errors.submitError ? <InlineAlertBanner severity="error" message={errors.submitError} /> : null}

        <div className="flex flex-col gap-3">
          <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionCoreIdentity')}</span>
          <div
            className="grid grid-cols-2 gap-2"
            role="radiogroup"
            aria-label={t('nodes.addDrawer.coreDriverAriaLabel')}
          >
            {(['xray', 'haproxy'] as const).map((type) => {
              const spec = form.availableCores.find((c) => c.type === type);
              const selected = fields.coreType === type;
              return (
                <button
                  key={type}
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  onClick={() => fields.setCoreType(type)}
                  className={
                    selected
                      ? 'waygate-pill-active flex items-center gap-2.5 rounded-md border border-accent-signal/50 px-3.5 py-3 text-left'
                      : 'flex items-center gap-2.5 rounded-md border border-line-hairline bg-input px-3.5 py-3 text-left hover:border-line-control'
                  }
                >
                  <span className={type === 'xray' ? 'text-series-teal' : 'text-series-orchid'}>
                    {type === 'xray' ? <CoreXray size={18} /> : <CoreHaproxy size={18} />}
                  </span>
                  <span className="flex flex-col">
                    <span className="type-table text-fg">
                      {spec?.display_name ?? (type === 'xray' ? 'Xray (VLESS)' : 'HAProxy')}
                    </span>
                    <span className="type-meta text-fg-muted">
                      {type === 'xray'
                        ? t('nodes.addDrawer.xrayDescription')
                        : t('nodes.addDrawer.haproxyDescription')}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField
              id="add-node-name"
              label={t('nodes.addDrawer.nodeName')}
              required
              error={errors.nameError ?? undefined}
            >
              <TextInput
                id="add-node-name"
                placeholder="edge-eu-01"
                monospace
                value={fields.name}
                hasError={Boolean(errors.nameError)}
                onChange={(e) => fields.setName(e.target.value)}
              />
            </FormField>

            <FormField id="add-node-label-base" label={t('nodes.addDrawer.hostLabelBase')} optional>
              <TextInput
                id="add-node-label-base"
                placeholder="DE Edge"
                value={fields.hostLabelBase}
                onChange={(e) => fields.setHostLabelBase(e.target.value)}
              />
            </FormField>
          </div>
        </div>

        <div className="flex flex-col gap-3">
          <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionNetwork')}</span>
          <FormField
            id="add-node-agent-addr"
            label={t('nodes.addDrawer.agentAddr')}
            required
            helperText={t('nodes.addDrawer.agentAddrHelper')}
            error={errors.agentAddrError ?? undefined}
          >
            <TextInput
              id="add-node-agent-addr"
              placeholder="10.250.0.11:9223"
              monospace
              value={fields.agentAddr}
              hasError={Boolean(errors.agentAddrError)}
              onChange={(e) => fields.setAgentAddr(e.target.value)}
            />
          </FormField>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="add-node-wg-ip" label={t('nodes.addDrawer.wgIp')} optional>
              <TextInput
                id="add-node-wg-ip"
                placeholder="10.250.0.11"
                monospace
                value={fields.wgIp}
                onChange={(e) => fields.setWgIp(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-domain" label={t('nodes.addDrawer.publicHostname')} optional>
              <TextInput
                id="add-node-domain"
                placeholder="edge-eu-01.example.com"
                monospace
                value={fields.publicDomain}
                onChange={(e) => fields.setPublicDomain(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-ipv4" label={t('nodes.addDrawer.publicIpv4')} optional>
              <TextInput
                id="add-node-ipv4"
                placeholder="198.51.100.11"
                monospace
                value={fields.publicIpv4}
                onChange={(e) => fields.setPublicIpv4(e.target.value)}
              />
            </FormField>
            <FormField id="add-node-ipv6" label={t('nodes.addDrawer.publicIpv6')} optional>
              <TextInput
                id="add-node-ipv6"
                placeholder="2001:db8::11"
                monospace
                value={fields.publicIpv6}
                onChange={(e) => fields.setPublicIpv6(e.target.value)}
              />
            </FormField>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <FormField
              id="add-node-direct-port"
              label={t('nodes.addDrawer.directPort')}
              error={errors.directPortError ?? undefined}
            >
              <TextInput
                id="add-node-direct-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(errors.directPortError)}
                value={fields.directPort}
                onChange={(e) => fields.setDirectPort(e.target.value)}
              />
            </FormField>
            <FormField
              id="add-node-transit-port"
              label={t('nodes.addDrawer.transitPort')}
              error={errors.transitPortError ?? undefined}
            >
              <TextInput
                id="add-node-transit-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(errors.transitPortError)}
                value={fields.transitPort}
                onChange={(e) => fields.setTransitPort(e.target.value)}
              />
            </FormField>
            <FormField
              id="add-node-cover-port"
              label={t('nodes.addDrawer.coverTlsPort')}
              error={errors.coverTlsPortError ?? undefined}
            >
              <TextInput
                id="add-node-cover-port"
                type="text"
                inputMode="numeric"
                monospace
                hasError={Boolean(errors.coverTlsPortError)}
                value={fields.coverTlsPort}
                onChange={(e) => fields.setCoverTlsPort(e.target.value)}
              />
            </FormField>
          </div>

          <div className="flex flex-wrap gap-4 pt-1">
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
              <input
                type="checkbox"
                checked={fields.enabled}
                onChange={(e) => fields.setEnabled(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.addDrawer.enabledOnCreation')}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
              <input
                type="checkbox"
                checked={fields.behindSniMux}
                onChange={(e) => fields.setBehindSniMux(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.addDrawer.behindSniMux')}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
              <input
                type="checkbox"
                checked={fields.publishIpv6}
                onChange={(e) => fields.setPublishIpv6(e.target.checked)}
                className="size-4 accent-accent"
              />
              <span>{t('nodes.addDrawer.publishIpv6')}</span>
            </label>
          </div>
        </div>

        {fields.coreType === 'xray' ? (
          <AddNodeXraySection
            clientTransport={fields.clientTransport}
            onClientTransportChange={fields.setClientTransport}
            transitTransport={fields.transitTransport}
            onTransitTransportChange={fields.setTransitTransport}
            realityMode={fields.realityMode}
            onRealityModeChange={fields.setRealityMode}
            realitySni={fields.realitySni}
            onRealitySniChange={fields.setRealitySni}
            realityDest={fields.realityDest}
            onRealityDestChange={fields.setRealityDest}
            realityDestError={errors.realityDestError}
            realityPrivateKey={fields.realityPrivateKey}
            onRealityPrivateKeyChange={fields.setRealityPrivateKey}
            realityPublicKey={fields.realityPublicKey}
            onRealityPublicKeyChange={fields.setRealityPublicKey}
            realityShortId={fields.realityShortId}
            onRealityShortIdChange={fields.setRealityShortId}
            shortIdError={errors.shortIdError}
            isKeygenPending={form.isKeygenPending}
            onGenerateKeypair={form.generateKeypair}
          />
        ) : null}

        <div className="flex flex-col gap-3">
          <span className="type-header text-fg-muted">{t('nodes.addDrawer.sectionProviders')}</span>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <FormField id="add-node-ip-provider" label={t('nodes.addDrawer.vmIpProvider')} optional>
              <Select
                id="add-node-ip-provider"
                value={fields.ipProviderId}
                onChange={(e) => fields.setIpProviderId(e.target.value)}
              >
                <option value="">{t('nodes.addDrawer.unbound')}</option>
                {form.vmProviders.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({p.kind})
                  </option>
                ))}
              </Select>
            </FormField>
            <FormField id="add-node-dns-provider" label={t('nodes.addDrawer.dnsProvider')} optional>
              <Select
                id="add-node-dns-provider"
                value={fields.dnsProviderId}
                onChange={(e) => fields.setDnsProviderId(e.target.value)}
              >
                <option value="">{t('nodes.addDrawer.unbound')}</option>
                {form.dnsProviders.map((p) => (
                  <option key={p.id} value={String(p.id)}>
                    {p.name} ({p.kind})
                  </option>
                ))}
              </Select>
            </FormField>
          </div>

          {fields.ipProviderId ? (
            <KeyValueMetaEditor
              idPrefix="add-ip-meta"
              label={t('nodes.addDrawer.ipProviderMeta')}
              entries={fields.ipProviderMeta}
              onChange={fields.setIpProviderMeta}
            />
          ) : null}

          {fields.dnsProviderId ? (
            <KeyValueMetaEditor
              idPrefix="add-dns-meta"
              label={t('nodes.addDrawer.dnsProviderMeta')}
              entries={fields.dnsProviderMeta}
              onChange={fields.setDnsProviderMeta}
            />
          ) : null}
        </div>
      </form>
    </Dialog>
  );
}
