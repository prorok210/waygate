import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{n as a,t as o}from"./AlertRuleDetailDrawer-CbE2-w8p.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l,waitFor:u}=__STORYBOOK_MODULE_TEST__,d={id:1,builtin_key:`node_down`,name:`Node Unreachable`,metric:`node_down`,operator:`==`,threshold:1,duration_sec:120,severity:`critical`,enabled:!0,is_builtin:!0,muted_until:`2026-12-03T12:00:00Z`},f=r.meta({title:`Alerts/AlertRuleDetailDrawer`,component:o,args:{rule:d,canMutate:!0,onClose:c(),onToggle:c(),onClearMute:c(),onEdit:c()}}),p=f.story({play:async()=>{let e=await l.findByRole(`dialog`);await u(()=>s(e).toBeVisible())}}),m=f.story({args:{rule:{...d,id:9,builtin_key:``,name:`High CPU Utilization`,metric:`cpu_pct`,operator:`>`,threshold:85,duration_sec:300,severity:`warning`,is_builtin:!1,muted_until:null},canMutate:!1}}),h=f.story({globals:{locale:`ru`}}),g=[`BuiltinMuted`,`CustomViewer`,`RussianLocale`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    rule: {
      ...SAMPLE_RULE,
      id: 9,
      builtin_key: '',
      name: 'High CPU Utilization',
      metric: 'cpu_pct',
      operator: '>',
      threshold: 85,
      duration_sec: 300,
      severity: 'warning',
      is_builtin: false,
      muted_until: null,
    },
    canMutate: false,
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{p as BuiltinMuted,m as CustomViewer,h as RussianLocale,g as __namedExportsOrder};