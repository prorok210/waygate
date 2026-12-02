import { useState } from 'react';
import type { RealityKeypairDTO } from '@/api/types';
import { Button, FormField, Key, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  parseOptionalInt,
  parseShortIdsInput,
  updateTopConfigField,
  type XrayResolvedConfig,
} from '../../model/nodeCoreModel';

export interface XrayRealitySectionProps {
  values: XrayResolvedConfig;
  coreConfig: Record<string, unknown>;
  onChangeConfig: (next: Record<string, unknown>) => void;
  generatedKeypair: RealityKeypairDTO | null;
  keygenPending: boolean;
  applyKeysPending: boolean;
  onGenerateKeypair: () => void;
  onApplyKeys: () => void;
}

export function XrayRealitySection({
  values,
  coreConfig,
  onChangeConfig,
  generatedKeypair,
  keygenPending,
  applyKeysPending,
  onGenerateKeypair,
  onApplyKeys,
}: XrayRealitySectionProps) {
  const { t } = useI18n();
  const [shortIdsDraft, setShortIdsDraft] = useState<string | null>(null);
  const shortIdsDisplay = shortIdsDraft ?? values.short_ids.join(', ');

  const update = (key: string, val: unknown) => onChangeConfig(updateTopConfigField(coreConfig, key, val));

  return (
    <section className="flex flex-col gap-3 rounded-md border border-line-divider bg-input/60 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col gap-0.5">
          <h4 className="type-header text-series-teal">{t('cores.xrayForm.realityTitle')}</h4>
          <span className="type-meta text-fg-muted">{t('cores.xrayForm.realitySubtitle')}</span>
        </div>
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Key size={14} />}
          loading={keygenPending}
          onClick={onGenerateKeypair}
        >
          {keygenPending ? t('cores.xrayForm.generatingKeypair') : t('cores.xrayForm.generateKeypair')}
        </Button>
      </div>

      {generatedKeypair ? (
        <div
          data-testid="xray-keygen-result"
          className="flex flex-col gap-2.5 rounded-md border border-ok/35 bg-ok-tint/50 p-3"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="type-meta text-fg">{t('cores.xrayForm.generatedKeyHint')}</span>
            <Button variant="secondary" size="sm" loading={applyKeysPending} onClick={onApplyKeys}>
              {applyKeysPending ? t('cores.xrayForm.applyingKeys') : t('cores.xrayForm.applyKeysToNode')}
            </Button>
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div className="flex flex-col gap-0.5">
              <span className="type-meta text-fg-muted">{t('cores.xrayForm.generatedPublicKey')}</span>
              <code translate="no" className="type-mono-sm truncate text-fg">
                {generatedKeypair.public_key}
              </code>
            </div>
            <div className="flex flex-col gap-0.5">
              <span className="type-meta text-fg-muted">{t('cores.xrayForm.generatedShortId')}</span>
              <code translate="no" className="type-mono-sm text-fg">
                {generatedKeypair.short_id}
              </code>
            </div>
          </div>
        </div>
      ) : null}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="core-xray-reality-mode" label={t('cores.xrayForm.realityMode')}>
          <Select
            id="core-xray-reality-mode"
            value={values.reality_mode}
            onChange={(e) => update('reality_mode', e.target.value)}
          >
            <option value="self_steal">{t('cores.xrayForm.realitySelfSteal')}</option>
            <option value="external">{t('cores.xrayForm.realityExternal')}</option>
          </Select>
        </FormField>
        <FormField id="core-xray-reality-sni" label={t('cores.xrayForm.realitySni')}>
          <TextInput
            id="core-xray-reality-sni"
            monospace
            placeholder="cdn.example.com"
            value={values.reality_sni}
            onChange={(e) => update('reality_sni', e.target.value)}
          />
        </FormField>
        <FormField id="core-xray-reality-dest" label={t('cores.xrayForm.realityDest')}>
          <TextInput
            id="core-xray-reality-dest"
            monospace
            placeholder="127.0.0.1:8443"
            value={values.reality_dest}
            onChange={(e) => update('reality_dest', e.target.value)}
          />
        </FormField>
        <FormField
          id="core-xray-short-ids"
          label={t('cores.xrayForm.shortIds')}
          helperText={t('cores.xrayForm.shortIdsHint')}
        >
          <TextInput
            id="core-xray-short-ids"
            monospace
            placeholder="01020304, a1b2c3d4"
            value={shortIdsDisplay}
            onChange={(e) => {
              setShortIdsDraft(e.target.value);
              const parsed = parseShortIdsInput(e.target.value);
              update('short_ids', parsed.length > 0 ? parsed : undefined);
            }}
            onBlur={() => setShortIdsDraft(null)}
          />
        </FormField>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <FormField id="core-xray-direct-port" label={t('cores.xrayForm.directPort')}>
          <TextInput
            id="core-xray-direct-port"
            type="text"
            inputMode="numeric"
            monospace
            value={String(values.direct_port)}
            onChange={(e) => update('direct_port', parseOptionalInt(e.target.value))}
          />
        </FormField>
        <FormField id="core-xray-transit-port" label={t('cores.xrayForm.transitPort')}>
          <TextInput
            id="core-xray-transit-port"
            type="text"
            inputMode="numeric"
            monospace
            value={String(values.transit_port)}
            onChange={(e) => update('transit_port', parseOptionalInt(e.target.value))}
          />
        </FormField>
        <FormField id="core-xray-cover-port" label={t('cores.xrayForm.coverTlsPort')}>
          <TextInput
            id="core-xray-cover-port"
            type="text"
            inputMode="numeric"
            monospace
            value={String(values.cover_tls_port)}
            onChange={(e) => update('cover_tls_port', parseOptionalInt(e.target.value))}
          />
        </FormField>
      </div>

      <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem] text-fg">
        <input
          id="core-xray-exit-sni-mux"
          type="checkbox"
          checked={values.exit_sni_mux}
          onChange={(e) => update('exit_sni_mux', e.target.checked)}
          className="size-4 accent-accent"
        />
        <span>{t('cores.xrayForm.exitSniMux')}</span>
      </label>
    </section>
  );
}
