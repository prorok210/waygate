import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{d as a,v as o,y as s}from"./fixtures-tQGdcdEY.js";import{n as c,t as l}from"./AccessGroupDetailDrawer-BUl_yxHV.js";var u,d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),s(),a(),i(),c(),t(),{expect:u,fn:d,screen:f,waitFor:p}=__STORYBOOK_MODULE_TEST__,m={id:1,name:`eu-standard`,description:`Standard European multi-hop access pool`,default_traffic_limit_bytes:0x3200000000,default_reset_strategy:`month`,chain_ids:[o[0].id,o[1].id],subscription_count:4,created_at:`2026-11-10T09:00:00Z`,updated_at:`2026-12-01T18:30:00Z`},h=r.meta({title:`Subscriptions/AccessGroupDetailDrawer`,component:l,args:{group:m,chains:o,canMutate:!0,onClose:d(),onEdit:d()}}),g=h.story({play:async()=>{let e=await f.findByRole(`dialog`);await p(()=>u(e).toBeVisible()),await u(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),_=h.story({args:{group:{...m,default_traffic_limit_bytes:0,default_reset_strategy:`none`,chain_ids:[],subscription_count:0},canMutate:!1}}),v=h.story({globals:{locale:`ru`}}),y=[`Default`,`UnlimitedEmptyViewer`,`RussianLocale`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    group: {
      ...SAMPLE_GROUP,
      default_traffic_limit_bytes: 0,
      default_reset_strategy: 'none',
      chain_ids: [],
      subscription_count: 0,
    },
    canMutate: false,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{g as Default,v as RussianLocale,_ as UnlimitedEmptyViewer,y as __namedExportsOrder};