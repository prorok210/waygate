import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DJb9Eoiz.js";import{a,i as o}from"./fixturesProviders-DLOmFyik.js";import{c as s}from"./fixtures-ukhovYUR.js";import{n as c,t as l}from"./ProviderMetaFieldsEditor-BtOVoQAW.js";var u,d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),s(),i(),c(),t(),{fn:u}=__STORYBOOK_MODULE_TEST__,d=a.find(e=>e.kind===`hetzner`),f=a.find(e=>e.kind===`sprintbox`),p=a.find(e=>e.kind===`cloudflare`),m=r.meta({title:`Nodes/ProviderMetaFieldsEditor`,component:l,args:{idPrefix:`story-meta`,label:`IP Provider Metadata`,provider:o[0],descriptor:d,entries:{server_id:`123456`,ip_type:`primary`},hideDerivedServerFields:!0,onChange:u()}}),h=m.story({}),g=m.story({args:{descriptor:f,entries:{server_id:`box-4869`},hideDerivedServerFields:!0}}),_=m.story({args:{hideDerivedServerFields:!1,entries:{server_id:`987654`,ip_type:`floating`,datacenter:`fsn1-dc14`,region_tag:`legacy-custom`}}}),v=m.story({args:{idPrefix:`story-dns-meta`,label:`DNS Provider Metadata`,provider:o[1],descriptor:p,hideDerivedServerFields:!1,entries:{record_name:`edge-1.example.com`,zone_id:`zone-example-001`,ttl:`120`}}}),y=m.story({args:{descriptor:void 0,hideDerivedServerFields:!1,provider:{...o[0],name:`custom-vps-plugin`,kind:`custom-vps`},entries:{project_id:`proj-01`}}}),b=[`HetznerWithServerPicker`,`SprintboxManualOverrideOnly`,`HetznerManualModeAllFields`,`CloudflareDnsNodeFields`,`ExternalPluginFallback`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: SPRINTBOX_DESC,
    entries: { server_id: 'box-4869' },
    hideDerivedServerFields: true,
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    hideDerivedServerFields: false,
    entries: {
      server_id: '987654',
      ip_type: 'floating',
      datacenter: 'fsn1-dc14',
      region_tag: 'legacy-custom',
    },
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    idPrefix: 'story-dns-meta',
    label: 'DNS Provider Metadata',
    provider: MOCK_PROVIDERS[1],
    descriptor: CLOUDFLARE_DESC,
    hideDerivedServerFields: false,
    entries: { record_name: 'edge-1.example.com', zone_id: 'zone-example-001', ttl: '120' },
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    descriptor: undefined,
    hideDerivedServerFields: false,
    provider: {
      ...MOCK_PROVIDERS[0]!,
      name: 'custom-vps-plugin',
      kind: 'custom-vps',
    },
    entries: { project_id: 'proj-01' },
  },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{v as CloudflareDnsNodeFields,y as ExternalPluginFallback,_ as HetznerManualModeAllFields,h as HetznerWithServerPicker,g as SprintboxManualOverrideOnly,b as __namedExportsOrder};