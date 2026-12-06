import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{_t as r,dt as i,n as a,t as o,vt as s,yt as c}from"./preview-Cara1p0n.js";import{n as l,t as u}from"./ProviderMetaFieldsEditor-CRw8Y7rv.js";var d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),c(),i(),o(),l(),t(),{fn:d}=__STORYBOOK_MODULE_TEST__,f=s.find(e=>e.kind===`hetzner`),p=s.find(e=>e.kind===`cloudflare`),m=a.meta({title:`Nodes/ProviderMetaFieldsEditor`,component:u,args:{idPrefix:`story-meta`,label:`IP Provider Metadata`,provider:r[0],descriptor:f,entries:{server_id:`123456`,ip_type:`primary`},onChange:d()}}),h=m.story({}),g=m.story({args:{entries:{server_id:`987654`,ip_type:`floating`,datacenter:`fsn1-dc14`,region_tag:`legacy-custom`}}}),_=m.story({args:{idPrefix:`story-dns-meta`,label:`DNS Provider Metadata`,provider:r[1],descriptor:p,entries:{record_name:`edge-1.example.com`,zone_id:`zone-example-001`,ttl:`120`}}}),v=m.story({args:{descriptor:void 0,provider:{...r[0],name:`legacy-manual`,kind:`manual`},entries:{note:`static-vps`}}}),y=[`HetznerTypedFields`,`HetznerFloatingAndAdvancedOpen`,`CloudflareDnsNodeFields`,`LegacyKeyValueFallback`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: {
      server_id: '987654',
      ip_type: 'floating',
      datacenter: 'fsn1-dc14',
      region_tag: 'legacy-custom',
    },
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    idPrefix: 'story-dns-meta',
    label: 'DNS Provider Metadata',
    provider: MOCK_PROVIDERS[1],
    descriptor: CLOUDFLARE_DESC,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: undefined,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'legacy-manual',
      kind: 'manual',
    },
    entries: { note: 'static-vps' },
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{_ as CloudflareDnsNodeFields,g as HetznerFloatingAndAdvancedOpen,h as HetznerTypedFields,v as LegacyKeyValueFallback,y as __namedExportsOrder};