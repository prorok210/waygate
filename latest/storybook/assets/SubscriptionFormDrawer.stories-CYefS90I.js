import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Dt as r,Ft as i,It as a,Mt as o,Pt as s,jt as c,n as l,t as u}from"./preview-DaDEc0C3.js";import{n as d,t as f}from"./SubscriptionFormDrawer-C-irbos3.js";var p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),u(),a(),c(),d(),t(),{expect:p,fn:m,screen:h}=__STORYBOOK_MODULE_TEST__,g={...r[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...r[1].core_config??{},default_listen_port:8443}},_=[o[0],{...o[2],entry_port:0},{...o[0],id:4,name:`nl-haproxy-auto-8443`,label:`NL HAProxy Default`,entry_port:0,hops:[{id:41,hop_order:0,kind:`node`,node_id:20,node_name:`edge-ha-8443`,gateway_id:null,gateway_name:``,transit_family:`wg0`,transit_uuid:``},o[0].hops[1]]}],v=l.meta({title:`Subscriptions/SubscriptionFormDrawer`,component:f,args:{open:!0,onOpenChange:m(),mode:`create`,defaultUserId:1,users:i,chains:_,nodes:[...r,g]}}),y=v.story({play:async()=>{let e=await h.findByRole(`dialog`);await p(e.textContent).toContain(`:443 (default)`),await p(e.textContent).toContain(`:8443 (default)`),await p(e.textContent).not.toContain(`:0`)}}),b=v.story({args:{mode:`edit`,subscription:s[0]}}),x=v.story({globals:{locale:`ru`},play:async()=>{let e=await h.findByRole(`dialog`);await p(e.textContent).toContain(`:443 (по умолч.)`),await p(e.textContent).toContain(`:8443 (по умолч.)`)}}),S=[`WithDefaultEntryPortChains`,`EditExistingSubscription`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (default)');
    await expect(dialog.textContent).toContain(':8443 (default)');
    await expect(dialog.textContent).not.toContain(':0');
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    subscription: MOCK_SUBSCRIPTIONS[0]!,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (по умолч.)');
    await expect(dialog.textContent).toContain(':8443 (по умолч.)');
  },
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{b as EditExistingSubscription,x as RussianLocale,y as WithDefaultEntryPortChains,S as __namedExportsOrder};