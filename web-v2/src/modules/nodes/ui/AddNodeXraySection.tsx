import type { ClientTransport, RealityMode, TransitTransport } from '@/api/types';
import { Button, FormField, Key, SecretInput, Select, TextInput } from '@/common/ui';
import { useI18n } from '@/i18n';
import { EXTENDED_CLIENT_TRANSPORTS, isExtendedClientTransport } from '../hooks/useAddNodeForm';

export interface AddNodeXraySectionProps {
  clientTransport: ClientTransport;
  onClientTransportChange: (value: ClientTransport) => void;
  transitTransport: TransitTransport;
  onTransitTransportChange: (value: TransitTransport) => void;
  realityMode: RealityMode;
  onRealityModeChange: (value: RealityMode) => void;
  realitySni: string;
  onRealitySniChange: (value: string) => void;
  realityDest: string;
  onRealityDestChange: (value: string) => void;
  realityDestError: string | null;
  realityPrivateKey: string;
  onRealityPrivateKeyChange: (value: string) => void;
  realityPublicKey: string;
  onRealityPublicKeyChange: (value: string) => void;
  realityShortId: string;
  onRealityShortIdChange: (value: string) => void;
  shortIdError: string | null;
  isKeygenPending: boolean;
  onGenerateKeypair: () => void;
}

export function AddNodeXraySection({
  clientTransport,
  onClientTransportChange,
  transitTransport,
  onTransitTransportChange,
  realityMode,
  onRealityModeChange,
  realitySni,
  onRealitySniChange,
  realityDest,
  onRealityDestChange,
  realityDestError,
  realityPrivateKey,
  onRealityPrivateKeyChange,
  realityPublicKey,
  onRealityPublicKeyChange,
  realityShortId,
  onRealityShortIdChange,
  shortIdError,
  isKeygenPending,
  onGenerateKeypair,
}: AddNodeXraySectionProps) {
  const { t } = useI18n();

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="type-header text-series-teal">{t('nodes.addDrawer.sectionXray')}</span>
        <Button
          variant="secondary"
          size="sm"
          leftIcon={<Key size={14} />}
          loading={isKeygenPending}
          onClick={onGenerateKeypair}
        >
          {t('nodes.generateRealityKeypair')}
        </Button>
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField
          id="add-node-client-transport"
          label={t('nodes.addDrawer.clientTransport')}
          helperText={
            isExtendedClientTransport(clientTransport)
              ? t('nodes.addDrawer.clientTransportExtendedHelper')
              : t('nodes.addDrawer.clientTransportNativeHelper')
          }
        >
          <Select
            id="add-node-client-transport"
            value={clientTransport}
            onChange={(e) => onClientTransportChange(e.target.value as ClientTransport)}
          >
            {EXTENDED_CLIENT_TRANSPORTS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </Select>
        </FormField>

        <FormField id="add-node-transit-transport" label={t('nodes.addDrawer.transitTransport')}>
          <Select
            id="add-node-transit-transport"
            value={transitTransport}
            onChange={(e) => onTransitTransportChange(e.target.value as TransitTransport)}
          >
            <option value="xhttp">xhttp</option>
            <option value="vision">vision</option>
          </Select>
        </FormField>

        <FormField id="add-node-reality-mode" label={t('nodes.addDrawer.realityMode')}>
          <Select
            id="add-node-reality-mode"
            value={realityMode}
            onChange={(e) => onRealityModeChange(e.target.value as RealityMode)}
          >
            <option value="self_steal">{t('nodes.addDrawer.realitySelfSteal')}</option>
            <option value="external">{t('nodes.addDrawer.realityExternal')}</option>
          </Select>
        </FormField>

        <FormField id="add-node-reality-sni" label={t('nodes.addDrawer.realitySni')} optional>
          <TextInput
            id="add-node-reality-sni"
            placeholder="edge-eu-01.example.com"
            monospace
            value={realitySni}
            onChange={(e) => onRealitySniChange(e.target.value)}
          />
        </FormField>
      </div>

      {realityMode === 'external' ? (
        <FormField
          id="add-node-reality-dest"
          label={t('nodes.addDrawer.realityDestExternal')}
          required
          error={realityDestError ?? undefined}
        >
          <TextInput
            id="add-node-reality-dest"
            placeholder="cdn.example.com:443"
            monospace
            value={realityDest}
            hasError={Boolean(realityDestError)}
            onChange={(e) => onRealityDestChange(e.target.value)}
          />
        </FormField>
      ) : null}

      <FormField id="add-node-reality-privkey" label={t('nodes.addDrawer.realityPrivateKey')} optional>
        <SecretInput
          id="add-node-reality-privkey"
          placeholder="43-char base64url X25519 private key"
          value={realityPrivateKey}
          onChange={(e) => onRealityPrivateKeyChange(e.target.value)}
        />
      </FormField>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <FormField id="add-node-reality-pubkey" label={t('nodes.addDrawer.realityPublicKey')} optional>
          <TextInput
            id="add-node-reality-pubkey"
            placeholder="Derived or generated"
            monospace
            value={realityPublicKey}
            onChange={(e) => onRealityPublicKeyChange(e.target.value)}
          />
        </FormField>
        <FormField
          id="add-node-reality-shortid"
          label={t('nodes.addDrawer.realityShortId')}
          optional
          error={shortIdError ?? undefined}
        >
          <TextInput
            id="add-node-reality-shortid"
            placeholder="a1b2c3d4"
            monospace
            value={realityShortId}
            hasError={Boolean(shortIdError)}
            onChange={(e) => onRealityShortIdChange(e.target.value)}
          />
        </FormField>
      </div>
    </div>
  );
}
