import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{n as a,t as o}from"./WebhookDetailDrawer-C2sCIij9.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l,waitFor:u}=__STORYBOOK_MODULE_TEST__,d={id:3,name:`ops-pager`,url:`https://hooks.example.com/waygate/ops`,events:[`node.offline`,`alert.fired`,`cluster.apply_failed`],enabled:!0,timeout_seconds:10,last_status_code:200,last_error:``,last_delivery_at:`2026-12-02T15:00:00Z`,created_at:`2026-11-20T10:00:00Z`,updated_at:`2026-12-02T15:00:00Z`},f=r.meta({title:`Webhooks/WebhookDetailDrawer`,component:o,args:{webhook:d,onClose:c(),onTest:c(),onOpenDeliveries:c(),onRotateSecret:c(),onEdit:c()}}),p=f.story({play:async()=>{let e=await l.findByRole(`dialog`);await u(()=>s(e).toBeVisible())}}),m=f.story({args:{webhook:{...d,enabled:!1,last_delivery_at:null,last_status_code:null,last_error:`context deadline exceeded (10s)`}}}),h=f.story({globals:{locale:`ru`}}),g=[`Healthy`,`NeverDeliveredError`,`RussianLocale`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    webhook: {
      ...SAMPLE_WEBHOOK,
      enabled: false,
      last_delivery_at: null,
      last_status_code: null,
      last_error: 'context deadline exceeded (10s)',
    },
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{p as Healthy,m as NeverDeliveredError,h as RussianLocale,g as __namedExportsOrder};