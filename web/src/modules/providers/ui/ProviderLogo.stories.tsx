import preview from '../../../../.storybook/preview';
import { ProviderLogo } from './ProviderLogo';

const meta = preview.meta({
  title: 'Providers/ProviderLogo',
  component: ProviderLogo,
  args: {
    kind: 'hetzner',
    category: 'vm',
    source: 'builtin',
    size: 'md',
    variant: 'brand',
  },
});

export const GalleryAllKinds = meta.story({
  render: () => (
    <div className="flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-center gap-4">
        {(
          [
            { kind: 'hetzner', label: 'Hetzner', category: 'vm', source: 'builtin' },
            { kind: 'cloudflare', label: 'Cloudflare', category: 'dns', source: 'builtin' },
            { kind: 'sprintbox', label: 'Sprintbox', category: 'vm', source: 'builtin' },
            { kind: 'webdock', label: 'Webdock', category: 'vm', source: 'builtin' },
            { kind: 'example-vm', label: 'VM Plugin', category: 'vm', source: 'plugin' },
            { kind: 'example-dns', label: 'DNS Plugin', category: 'dns', source: 'plugin' },
            { kind: 'manual', label: 'Legacy Manual', category: 'vm', source: undefined },
          ] as const
        ).map((item) => (
          <div key={item.kind} className="flex flex-col items-center gap-2">
            <div className="flex items-center gap-2">
              <ProviderLogo kind={item.kind} category={item.category} source={item.source} size="sm" />
              <ProviderLogo kind={item.kind} category={item.category} source={item.source} size="md" />
              <ProviderLogo kind={item.kind} category={item.category} source={item.source} size="lg" />
            </div>
            <span className="type-mono-sm text-fg-secondary">{item.label}</span>
          </div>
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-3 border-t border-line-divider pt-4">
        <span className="type-header text-fg-muted">Mono:</span>
        <ProviderLogo kind="hetzner" category="vm" size="md" variant="mono" />
        <ProviderLogo kind="cloudflare" category="dns" size="md" variant="mono" />
        <ProviderLogo kind="sprintbox" category="vm" size="md" variant="mono" />
        <ProviderLogo kind="webdock" category="vm" size="md" variant="mono" />
        <ProviderLogo kind="example-vm" category="vm" source="plugin" size="md" variant="mono" />
        <ProviderLogo kind="example-dns" category="dns" source="plugin" size="md" variant="mono" />
      </div>
    </div>
  ),
});
