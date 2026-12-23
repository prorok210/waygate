import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-BPZlmDUC.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{n as i,t as a}from"./ProviderLogo-QhjZcits.js";var o,s,c,l;function u(){return(u=e((()=>{n(),i(),o=r(),s=t.meta({title:`Providers/ProviderLogo`,component:a,args:{kind:`cloudflare`,category:`dns`,source:`builtin`,size:`md`,variant:`brand`}}),c=s.story({render:()=>(0,o.jsxs)(`div`,{className:`flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5`,children:[(0,o.jsx)(`div`,{className:`flex flex-wrap items-center gap-4`,children:[{kind:`cloudflare`,label:`Cloudflare DNS`,category:`dns`,source:`builtin`},{kind:`custom-dns`,label:`DNS Fallback`,category:`dns`,source:`builtin`}].map(e=>(0,o.jsxs)(`div`,{className:`flex flex-col items-center gap-2`,children:[(0,o.jsxs)(`div`,{className:`flex items-center gap-2`,children:[(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`sm`}),(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`md`}),(0,o.jsx)(a,{kind:e.kind,category:e.category,source:e.source,size:`lg`})]}),(0,o.jsx)(`span`,{className:`type-mono-sm text-fg-secondary`,children:e.label})]},e.kind))}),(0,o.jsxs)(`div`,{className:`flex flex-wrap items-center gap-3 border-t border-line-divider pt-4`,children:[(0,o.jsx)(`span`,{className:`type-header text-fg-muted`,children:`Mono:`}),(0,o.jsx)(a,{kind:`cloudflare`,category:`dns`,size:`md`,variant:`mono`}),(0,o.jsx)(a,{kind:`custom-dns`,category:`dns`,size:`md`,variant:`mono`})]})]})}),l=[`GalleryAllKinds`],c.input.parameters={...c.input.parameters,docs:{...c.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...c.input.parameters?.docs?.source}}}})))()}u();export{c as GalleryAllKinds,l as __namedExportsOrder};