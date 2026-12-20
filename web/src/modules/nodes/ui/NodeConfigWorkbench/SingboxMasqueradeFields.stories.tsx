import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../../.storybook/preview';
import { draftFromSingboxInbound, type SingboxInboundDraft } from '../../model/singboxInboundDraft';
import { SingboxMasqueradeFields } from './SingboxMasqueradeFields';

function StatefulMasquerade({ initial, error }: { initial: SingboxInboundDraft; error?: string }) {
  const [draft, setDraft] = useState(initial);
  return (
    <div className="max-w-xl rounded-lg border border-line-hairline bg-surface p-4">
      <SingboxMasqueradeFields
        idPrefix="story-masq"
        draft={draft}
        errors={error ? { masquerade: error } : {}}
        onChange={setDraft}
      />
    </div>
  );
}

const makeDraft = (masquerade?: Parameters<typeof draftFromSingboxInbound>[0]['masquerade']) =>
  draftFromSingboxInbound({
    tag: 'hy2-443',
    enabled: true,
    protocol: 'hysteria2',
    port: 443,
    security_mode: 'tls',
    tls_cert_file: '/etc/sing-box/cert.pem',
    tls_key_file: '/etc/sing-box/key.pem',
    masquerade,
  });

const meta = preview.meta({
  title: 'Nodes/SingboxMasqueradeFields',
  component: SingboxMasqueradeFields,
  parameters: { layout: 'padded' },
  args: {
    idPrefix: 'story-masq',
    draft: makeDraft(),
    errors: {},
    onChange: fn(),
  },
});

export const Disabled = meta.story({
  render: () => <StatefulMasquerade initial={makeDraft()} />,
});

export const FileMode = meta.story({
  render: () => <StatefulMasquerade initial={makeDraft('file:///var/lib/cover-site')} />,
});

export const ProxyRewriteHost = meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft({ type: 'proxy', url: 'https://example.com', rewrite_host: true })}
    />
  ),
});

export const StringMode = meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft({
        type: 'string',
        status_code: 200,
        headers: { 'Content-Type': 'text/plain' },
        content: 'ok',
      })}
    />
  ),
});

export const FileValidationError = meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft('file:///var/lib/../etc')}
      error='Enter an absolute local path (for example /var/lib/cover-site) without ".." or control characters.'
    />
  ),
});

export const FileModeRussian = meta.story({
  globals: { locale: 'ru' },
  render: () => <StatefulMasquerade initial={makeDraft('file:///var/lib/cover-site')} />,
});
