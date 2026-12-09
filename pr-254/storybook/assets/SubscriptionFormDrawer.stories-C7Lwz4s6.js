import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{At as r,Dt as i,Ft as a,Nt as o,Pt as s,jt as c,n as l,t as u}from"./preview-DgyndrWm.js";import{n as d,t as f}from"./SubscriptionFormDrawer-rDtDeYl5.js";var p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),u(),a(),r(),d(),t(),{expect:p,fn:m,screen:h}=__STORYBOOK_MODULE_TEST__,g={...i[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...i[1].core_config??{},default_listen_port:8443}},_=[c[0],{...c[2],entry_port:0},{...c[0],id:4,name:`nl-haproxy-auto-8443`,label:`NL HAProxy Default`,entry_port:0,hops:[{id:41,hop_order:0,kind:`node`,node_id:20,node_name:`edge-ha-8443`,gateway_id:null,gateway_name:``,transit_family:`wg0`,transit_uuid:``},c[0].hops[1]]}],v=l.meta({title:`Subscriptions/SubscriptionFormDrawer`,component:f,args:{open:!0,onOpenChange:m(),mode:`create`,defaultUserId:1,users:s,chains:_,nodes:[...i,g]}}),y=v.story({play:async()=>{let e=await h.findByRole(`dialog`);await p(e.textContent).toContain(`:443 (default)`),await p(e.textContent).toContain(`:8443 (default)`),await p(e.textContent).not.toContain(`:0`)}}),b=v.story({args:{mode:`edit`,subscription:o[0]}}),x=v.story({globals:{locale:`ru`},play:async()=>{let e=await h.findByRole(`dialog`);await p(e.textContent).toContain(`:443 (по умолч.)`),await p(e.textContent).toContain(`:8443 (по умолч.)`)}}),S=[`WithDefaultEntryPortChains`,`EditExistingSubscription`,`RussianLocale`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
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