import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{i as a,n as o,r as s}from"./fixturesProviders-Br1cTcGi.js";import{a as c,d as l}from"./fixtures-tQGdcdEY.js";import{n as u,t as d}from"./ProviderDetailDrawer-ClgunmSi.js";var f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),a(),l(),i(),u(),t(),{expect:f,fn:p,screen:m,waitFor:h}=__STORYBOOK_MODULE_TEST__,g=o[0],_=s.find(e=>e.kind===g.kind),v=r.meta({title:`Providers/ProviderDetailDrawer`,component:d,args:{provider:g,descriptor:_,boundNodes:c.slice(0,2),canMutate:!0,onClose:p(),onTestConnection:p(),onEdit:p()}}),y=v.story({play:async()=>{let e=await m.findByRole(`dialog`);await h(()=>f(e).toBeVisible()),await f(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),b=v.story({args:{boundNodes:[],liveTestState:{ok:!1,detail:`Cloudflare API token lacks Zone.DNS:Edit permission`}}}),x=v.story({args:{canMutate:!1}}),S=v.story({globals:{locale:`ru`}}),C=[`Default`,`UnboundError`,`ViewerReadOnly`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    boundNodes: [],
    liveTestState: {
      ok: false,
      detail: 'Cloudflare API token lacks Zone.DNS:Edit permission',
    },
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: { canMutate: false },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{y as Default,S as RussianLocale,b as UnboundError,x as ViewerReadOnly,C as __namedExportsOrder};