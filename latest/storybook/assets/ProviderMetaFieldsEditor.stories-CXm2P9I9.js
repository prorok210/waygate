import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Lt as i,Rt as a,n as o,t as s}from"./preview-DgyndrWm.js";import{n as c,t as l}from"./ProviderMetaFieldsEditor-0IVKwdeE.js";var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),r(),s(),c(),t(),{fn:u}=__STORYBOOK_MODULE_TEST__,d=a.find(e=>e.kind===`hetzner`),f=a.find(e=>e.kind===`cloudflare`),p=o.meta({title:`Nodes/ProviderMetaFieldsEditor`,component:l,args:{idPrefix:`story-meta`,label:`IP Provider Metadata`,provider:i[0],descriptor:d,entries:{server_id:`123456`,ip_type:`primary`},onChange:u()}}),m=p.story({}),h=p.story({args:{entries:{server_id:`987654`,ip_type:`floating`,datacenter:`fsn1-dc14`,region_tag:`legacy-custom`}}}),g=p.story({args:{idPrefix:`story-dns-meta`,label:`DNS Provider Metadata`,provider:i[1],descriptor:f,entries:{record_name:`edge-1.example.com`,zone_id:`zone-example-001`,ttl:`120`}}}),_=p.story({args:{descriptor:void 0,provider:{...i[0],name:`legacy-manual`,kind:`manual`},entries:{note:`static-vps`}}}),v=[`HetznerTypedFields`,`HetznerFloatingAndAdvancedOpen`,`CloudflareDnsNodeFields`,`LegacyKeyValueFallback`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: {
      server_id: '987654',
      ip_type: 'floating',
      datacenter: 'fsn1-dc14',
      region_tag: 'legacy-custom',
    },
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    idPrefix: 'story-dns-meta',
    label: 'DNS Provider Metadata',
    provider: MOCK_PROVIDERS[1],
    descriptor: CLOUDFLARE_DESC,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: undefined,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'legacy-manual',
      kind: 'manual',
    },
    entries: { note: 'static-vps' },
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as CloudflareDnsNodeFields,h as HetznerFloatingAndAdvancedOpen,m as HetznerTypedFields,_ as LegacyKeyValueFallback,v as __namedExportsOrder};