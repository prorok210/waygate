import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{n as a,t as o}from"./AlertMuteDetailDrawer-BqcJ426C.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l,waitFor:u}=__STORYBOOK_MODULE_TEST__,d={id:7,rule_id:4,rule_name:`High CPU Utilization`,node_id:2,node_name:`edge-eu-01`,mode:`duration`,muted_until:`2026-12-02T17:00:00Z`,reason:`Planned HAProxy TLS benchmark window`,created_by:`admin-ops`,created_at:`2026-12-02T14:00:00Z`},f=r.meta({title:`Alerts/AlertMuteDetailDrawer`,component:o,args:{mute:d,canMutate:!0,onClose:c(),onRequestUnmute:c()}}),p=f.story({play:async()=>{let e=await l.findByRole(`dialog`);await u(()=>s(e).toBeVisible()),await s(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),m=f.story({args:{mute:{...d,mode:`until_resolved`,muted_until:null,node_id:null,node_name:``},canMutate:!1}}),h=f.story({globals:{locale:`ru`}}),g=[`DurationMute`,`UntilResolvedViewer`,`RussianLocale`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mute: {
      ...SAMPLE_MUTE,
      mode: 'until_resolved',
      muted_until: null,
      node_id: null,
      node_name: '',
    },
    canMutate: false,
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{p as DurationMute,h as RussianLocale,m as UntilResolvedViewer,g as __namedExportsOrder};