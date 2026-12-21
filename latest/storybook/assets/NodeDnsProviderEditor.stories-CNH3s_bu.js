import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CGNorhlc.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{a as s,i as c,o as l,t as u}from"./fixturesProviders-Bfir8aXh.js";import{n as d,t as f}from"./NodeDnsProviderEditor--bwPK0dV.js";function p(e){let[t,n]=(0,m.useState)(e.entries),[r,i]=(0,m.useState)(e.publicDomain??``);return(0,h.jsx)(f,{...e,entries:t,publicDomain:r,onChange:(t,r)=>{n(t),r?.fqdn!==void 0&&i(r.fqdn),e.onChange(t,r)}})}var m,h,g,_,v,y,b,x,S,C,w,T,E;function D(){return(D=e((()=>{n(),m=a(),i(),l(),d(),h=o(),t(),{fn:g}=__STORYBOOK_MODULE_TEST__,_=c[1],v=s.find(e=>e.kind===`cloudflare`),y=r.meta({title:`Nodes/NodeDnsProviderEditor`,component:f,args:{idPrefix:`story-dns`,provider:_,descriptor:v,zones:u,loadingZones:!1,refreshingZones:!1,zonesError:null,entries:{zone_id:`zone-example-001`,record_name:`edge-eu-01.example.com`},publicDomain:`edge-eu-01.example.com`,nodeNameHint:`edge-eu-01`,onRefreshZones:g(),onChange:g()}}),b=y.story({render:e=>(0,h.jsx)(p,{...e})}),x=y.story({render:e=>(0,h.jsx)(p,{...e}),args:{entries:{zone_id:`zone-example-002`,record_name:`de-01.edge.example.com`,proxied:`true`,ttl:`300`},publicDomain:`de-01.edge.example.com`}}),S=y.story({args:{zones:[],loadingZones:!0,entries:{},publicDomain:``}}),C=y.story({render:e=>(0,h.jsx)(p,{...e}),args:{zones:[],zonesError:`bad_gateway: cloudflare API error HTTP 401: invalid credentials`,entries:{},publicDomain:``}}),w=y.story({render:e=>(0,h.jsx)(`div`,{className:`max-w-[345px]`,children:(0,h.jsx)(p,{...e})})}),T=y.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e})}),E=[`Default`,`ProxiedWithCustomTtl`,`LoadingZones`,`ZonesErrorFallback`,`MobileNarrow`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
  args: {
    entries: {
      zone_id: 'zone-example-002',
      record_name: 'de-01.edge.example.com',
      proxied: 'true',
      ttl: '300',
    },
    publicDomain: 'de-01.edge.example.com',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    zones: [],
    loadingZones: true,
    entries: {},
    publicDomain: '',
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
  args: {
    zones: [],
    zonesError: 'bad_gateway: cloudflare API error HTTP 401: invalid credentials',
    entries: {},
    publicDomain: '',
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <InteractiveDnsEditor {...args} />
    </div>
  ),
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractiveDnsEditor {...args} />,
})`,...T.input.parameters?.docs?.source}}}})))()}D();export{b as Default,S as LoadingZones,w as MobileNarrow,x as ProxiedWithCustomTtl,T as RussianLocale,C as ZonesErrorFallback,E as __namedExportsOrder};