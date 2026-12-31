import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C8Fx_0eq.js";import{n as a,t as o}from"./ApiTokenDetailDrawer-CrVPAbXU.js";var s,c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),a(),t(),{expect:s,fn:c,screen:l,waitFor:u}=__STORYBOOK_MODULE_TEST__,d={id:5,admin_id:1,name:`ci-deploy-bot`,token_prefix:`wg_pat_abcd`,role:`operator`,scopes:[`read:nodes`,`read:chains`,`write:chains`],allowed_cidrs:[`192.0.2.0/24`,`2001:db8::/32`],expires_at:`2027-06-01T00:00:00Z`,last_used_at:`2026-12-02T14:40:00Z`,revoked_at:null,created_at:`2026-11-01T09:00:00Z`},f=r.meta({title:`ApiTokens/ApiTokenDetailDrawer`,component:o,args:{token:d,onClose:c(),onRevoke:c()}}),p=f.story({play:async()=>{let e=await l.findByRole(`dialog`);await u(()=>s(e).toBeVisible())}}),m=f.story({args:{token:{...d,allowed_cidrs:[],revoked_at:`2026-12-02T15:10:00Z`}}}),h=f.story({globals:{locale:`ru`}}),g=[`Active`,`Revoked`,`RussianLocale`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    token: {
      ...SAMPLE_TOKEN,
      allowed_cidrs: [],
      revoked_at: '2026-12-02T15:10:00Z',
    },
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{p as Active,m as Revoked,h as RussianLocale,g as __namedExportsOrder};