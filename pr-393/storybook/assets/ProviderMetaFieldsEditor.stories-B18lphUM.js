import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CRCW6qBv.js";import{i as a,n as o,r as s}from"./fixturesProviders-Br1cTcGi.js";import{d as c}from"./fixtures-DTO4psrU.js";import{n as l,t as u}from"./ProviderMetaFieldsEditor-VXSvrpzA.js";var d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),a(),c(),i(),l(),t(),{fn:d}=__STORYBOOK_MODULE_TEST__,f=s.find(e=>e.kind===`cloudflare`),p=r.meta({title:`Nodes/ProviderMetaFieldsEditor`,component:u,args:{idPrefix:`story-dns-meta`,label:`DNS Provider Metadata`,provider:o[0],descriptor:f,entries:{record_name:`edge-1.example.com`,zone_id:`zone-example-001`,ttl:`120`},onChange:d()}}),m=p.story({}),h=p.story({args:{entries:{record_name:`edge-1.example.com`,zone_id:`zone-example-001`,proxied:`false`,ttl:`60`,region_tag:`eu-central`}}}),g=p.story({args:{descriptor:void 0,provider:{...o[0],name:`custom-dns-account`,kind:`cloudflare`},entries:{zone_id:`zone-example-001`,project_id:`proj-01`}}}),_=[`CloudflareDnsNodeFields`,`CloudflareWithCustomMeta`,`UnschematizedProviderFallback`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: {
      record_name: 'edge-1.example.com',
      zone_id: 'zone-example-001',
      proxied: 'false',
      ttl: '60',
      region_tag: 'eu-central',
    },
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: undefined,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'custom-dns-account',
      kind: 'cloudflare',
    },
    entries: { zone_id: 'zone-example-001', project_id: 'proj-01' },
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{m as CloudflareDnsNodeFields,h as CloudflareWithCustomMeta,g as UnschematizedProviderFallback,_ as __namedExportsOrder};