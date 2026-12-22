import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DR17QGom.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{Wt as o,t as s,tt as c}from"./ui-DuKRyY5-.js";import{ts as l}from"./i18n-BwrkO6VY.js";var u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),s(),u=a(),t(),{expect:d,fn:f}=__STORYBOOK_MODULE_TEST__,p=r.meta({title:`UI/EmptyState`,component:c,args:{icon:(0,u.jsx)(o,{size:20}),title:`No cluster nodes registered`,description:`Register your first edge or exit node over the WireGuard overlay to start routing.`,primaryAction:{label:`Add Node`,leftIcon:(0,u.jsx)(l,{size:14}),onClick:f()},secondaryAction:{label:`Read Setup Guide`,onClick:f()}}}),m=p.story({play:async({canvas:e})=>{await d(e.getByRole(`heading`,{level:3,name:`No cluster nodes registered`})).toBeVisible()}}),h=p.story({args:{headingLevel:`h2`},play:async({canvas:e})=>{await d(e.getByRole(`heading`,{level:2,name:`No cluster nodes registered`})).toBeVisible()}}),g=[`Default`,`HeadingLevelH2`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole('heading', { level: 3, name: 'No cluster nodes registered' }),
    ).toBeVisible();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    headingLevel: 'h2',
  },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole('heading', { level: 2, name: 'No cluster nodes registered' }),
    ).toBeVisible();
  },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{m as Default,h as HeadingLevelH2,g as __namedExportsOrder};