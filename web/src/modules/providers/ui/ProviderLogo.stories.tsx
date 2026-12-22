import preview from '../../../../.storybook/preview';
import { ProviderLogo } from './ProviderLogo';

const meta = preview.meta({
  title: 'Providers/ProviderLogo',
  component: ProviderLogo,
  args: {
    kind: 'cloudflare',
    category: 'dns',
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
            { kind: 'cloudflare', label: 'Cloudflare DNS', category: 'dns', source: 'builtin' },
            { kind: 'custom-dns', label: 'DNS Fallback', category: 'dns', source: 'builtin' },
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
        <ProviderLogo kind="cloudflare" category="dns" size="md" variant="mono" />
        <ProviderLogo kind="custom-dns" category="dns" size="md" variant="mono" />
      </div>
    </div>
  ),
});
