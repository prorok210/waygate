import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BO_HHm7X.js";import{_ as a,a as o,d as s,g as c,m as l,v as u,y as d}from"./fixtures-BSet8O4w.js";import{n as f,t as p}from"./SubscriptionFormDrawer-Bt8bAdtk.js";var m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),i(),a(),d(),s(),f(),t(),{expect:m,fn:h,screen:g}=__STORYBOOK_MODULE_TEST__,_={...o[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...o[1].core_config??{},default_listen_port:8443}},v=[u[0],{...u[2],entry_port:0},{...u[0],id:4,name:`nl-haproxy-auto-8443`,label:`NL HAProxy Default`,entry_port:0,hops:[{id:41,hop_order:0,kind:`node`,node_id:20,node_name:`edge-ha-8443`,gateway_id:null,gateway_name:``,transit_family:`wg0`,transit_inbound_tag:``,fallback_transit_inbound_tag:``,transit_uuid:``},u[0].hops[1]]}],y=r.meta({title:`Subscriptions/SubscriptionFormDrawer`,component:p,args:{open:!0,onOpenChange:h(),mode:`create`,defaultUserId:1,users:c,chains:v,nodes:[...o,_]}}),b=y.story({play:async()=>{let e=await g.findByRole(`dialog`);await m(e.textContent).toContain(`:443 (default)`),await m(e.textContent).toContain(`:8443 (default)`),await m(e.textContent).not.toContain(`:0`)}}),x=y.story({args:{mode:`edit`,subscription:l[0]}}),S=y.story({globals:{locale:`ru`},play:async()=>{let e=await g.findByRole(`dialog`);await m(e.textContent).toContain(`:443 (по умолч.)`),await m(e.textContent).toContain(`:8443 (по умолч.)`)}}),C=[`WithDefaultEntryPortChains`,`EditExistingSubscription`,`RussianLocale`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (default)');
    await expect(dialog.textContent).toContain(':8443 (default)');
    await expect(dialog.textContent).not.toContain(':0');
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mode: 'edit',
    subscription: MOCK_SUBSCRIPTIONS[0]!,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await expect(dialog.textContent).toContain(':443 (по умолч.)');
    await expect(dialog.textContent).toContain(':8443 (по умолч.)');
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{x as EditExistingSubscription,S as RussianLocale,b as WithDefaultEntryPortChains,C as __namedExportsOrder};