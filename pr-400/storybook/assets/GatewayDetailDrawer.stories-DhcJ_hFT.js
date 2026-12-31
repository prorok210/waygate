import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{_ as a,d as o,p as s,v as c,y as l}from"./fixtures-tQGdcdEY.js";import{n as u,t as d}from"./GatewayDetailDrawer-Brw0-JpY.js";var f,p,m,h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),a(),l(),o(),i(),u(),t(),{expect:f,fn:p,screen:m,waitFor:h}=__STORYBOOK_MODULE_TEST__,g=r.meta({title:`Gateways/GatewayDetailDrawer`,component:d,args:{gateway:s[0],linkedChains:[c[0]],canMutate:!0,onClose:p(),onProbe:p(),onEdit:p()}}),_=g.story({play:async()=>{let e=await m.findByRole(`dialog`);await h(()=>f(e).toBeVisible()),await f(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),v=g.story({args:{gateway:{...s[0],last_probe_egress_ip:`198.51.100.77`}}}),y=g.story({args:{gateway:{...s[0],last_probe_ok:!1,last_probe_error:`tls handshake timeout`,last_probe_rtt_ms:0},linkedChains:[]}}),b=g.story({args:{canMutate:!1}}),x=g.story({globals:{locale:`ru`}}),S=g.story({globals:{theme:`light`}}),C=g.story({globals:{viewport:{value:`mobile1`}}}),w=[`Healthy`,`DistinctEgressIp`,`ProbeFailed`,`ViewerReadOnly`,`RussianLocale`,`LightTheme`,`MobileViewport`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateway: {
      ...MOCK_GATEWAYS[0]!,
      last_probe_egress_ip: '198.51.100.77',
    },
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    gateway: {
      ...MOCK_GATEWAYS[0]!,
      last_probe_ok: false,
      last_probe_error: 'tls handshake timeout',
      last_probe_rtt_ms: 0,
    },
    linkedChains: [],
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    canMutate: false,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { theme: 'light' },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { viewport: { value: 'mobile1' } },
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{v as DistinctEgressIp,_ as Healthy,S as LightTheme,C as MobileViewport,y as ProbeFailed,x as RussianLocale,b as ViewerReadOnly,w as __namedExportsOrder};