import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-3Qfxfbj3.js";import{n as a,t as o}from"./MirrorDetailDrawer-8SbgTDwt.js";import{n as s,t as c}from"./fixturesMirrors-BjQbNXSj.js";var l,u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),s(),i(),a(),t(),{expect:l,fn:u,screen:d,waitFor:f}=__STORYBOOK_MODULE_TEST__,p=r.meta({title:`Mirrors/MirrorDetailDrawer`,component:o,args:{mirror:c[0],canMutate:!0,onClose:u(),onCheck:u(),onRenew:u(),onToggleEnabled:u(),onEdit:u()}}),m=p.story({play:async()=>{let e=await d.findByRole(`dialog`);await f(()=>l(e).toBeVisible()),await l(e.querySelector(`svg.lucide-arrow-up-right`)).toBeNull()}}),h=p.story({args:{mirror:c[1]}}),g=p.story({args:{canMutate:!1}}),_=p.story({globals:{locale:`ru`}}),v=[`ActiveMirror`,`DegradedAcme`,`ViewerReadOnly`,`RussianLocale`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    mirror: MOCK_MIRRORS[1]!,
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: { canMutate: false },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{m as ActiveMirror,h as DegradedAcme,_ as RussianLocale,g as ViewerReadOnly,v as __namedExportsOrder};