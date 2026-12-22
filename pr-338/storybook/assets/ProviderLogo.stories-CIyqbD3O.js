import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-CleCwJZb.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{n as i,t as a}from"./ProviderLogo-DbRwpGE4.js";var o,s,c,l;function u(){return(u=e((()=>{n(),i(),o=r(),s=t.meta({title:`Providers/ProviderLogo`,component:a,args:{kind:`hetzner`,category:`vm`,source:`builtin`,size:`md`,variant:`brand`}}),c=s.story({render:()=>(0,o.jsxs)(`div`,{className:`flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5`,children:[(0,o.jsx)(`div`,{className:`flex flex-wrap items-center gap-4`,children:[{kind:`hetzner`,label:`Hetzner`,category:`vm`,source:`builtin`},{kind:`cloudflare`,label:`Cloudflare`,category:`dns`,source:`builtin`},{kind:`sprintbox`,label:`Sprintbox`,category:`vm`,source:`builtin`},{kind:`webdock`,label:`Webdock`,category:`vm`,source:`builtin`},{kind:`example-vm`,label:`VM Plugin`,category:`vm`,source:`plugin`},{kind:`example-dns`,label:`DNS Plugin`,category:`dns`,source:`plugin`},{kind:`manual`,label:`Legacy Manual`,category:`vm`,source:void 0}].map(e=>(0,o.jsxs)(`div`,{className:`flex flex-col items-center gap-2`,children:[(0,o.jsxs)(`div`,{className:`flex items-center gap-2`,children:[(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`sm`}),(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`md`}),(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`lg`})]}),(0,o.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e.label})]},e.kind))}),(0,o.jsxs)(`div`,{className:`flex flex-wrap items-center gap-3 border-t border-line-divider pt-4`,children:[(0,o.jsx)(`span`,{className:`type-header text-fg-muted`,children:`Mono:`}),(0,o.jsx)(a,{kind:`hetzner`,category:`vm`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`cloudflare`,category:`dns`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`sprintbox`,category:`vm`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`webdock`,category:`vm`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`example-vm`,category:`vm`,source:`plugin`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`example-dns`,category:`dns`,source:`plugin`,size:`md`,variant:`mono`})]})]})}),l=[`GalleryAllKinds`],c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...c.input.parameters?.docs?.source}}}})))()}u();export{c as GalleryAllKinds,l as __namedExportsOrder};