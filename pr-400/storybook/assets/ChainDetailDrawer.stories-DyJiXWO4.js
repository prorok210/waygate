import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{_ as a,a as o,d as s,p as c,v as l,y as u}from"./fixtures-tQGdcdEY.js";import{n as d,t as f}from"./ChainDetailDrawer-DRCdc-g4.js";var p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O;function k(){return(k=e((()=>{n(),a(),u(),s(),i(),d(),t(),{expect:p,fn:m,screen:h,waitFor:g}=__STORYBOOK_MODULE_TEST__,_=new Map(o.map(e=>[e.id,e])),v=new Map(c.map(e=>[e.id,e])),y=r.meta({title:`Chains/ChainDetailDrawer`,component:f,args:{chain:l[0],nodesById:_,gatewaysById:v,subCount:2,canMutate:!0,onClose:m(),onProbe:m(),onOpenEditor:m()}}),b=y.story({play:async()=>{let e=await h.findByRole(`dialog`);await g(()=>p(e).toBeVisible()),await p(e.querySelector(`a[href="/gateways?gateway=1"]`)).not.toBeNull()}}),x=y.story({args:{chain:l[1],subCount:1}}),S=y.story({args:{chain:l[2],subCount:1}}),C=y.story({args:{chain:l[3],subCount:0}}),w=y.story({args:{canMutate:!1}}),T=y.story({globals:{locale:`ru`}}),E=y.story({globals:{theme:`light`}}),D=y.story({globals:{viewport:{value:`mobile1`}}}),O=[`GatewayEgress`,`DirectEgress`,`BlackholeWithProbeError`,`MultiHopSingboxAndXray`,`ViewerReadOnly`,`RussianLocale`,`LightTheme`,`MobileViewport`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('a[href="/gateways?gateway=1"]')).not.toBeNull();
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: MOCK_CHAINS[1]!,
    subCount: 1,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: MOCK_CHAINS[2]!,
    subCount: 1,
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: MOCK_CHAINS[3]!,
    subCount: 0,
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    canMutate: false,
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { theme: 'light' },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { viewport: { value: 'mobile1' } },
})`,...D.input.parameters?.docs?.source}}}})))()}k();export{S as BlackholeWithProbeError,x as DirectEgress,b as GatewayEgress,E as LightTheme,D as MobileViewport,C as MultiHopSingboxAndXray,T as RussianLocale,w as ViewerReadOnly,O as __namedExportsOrder};