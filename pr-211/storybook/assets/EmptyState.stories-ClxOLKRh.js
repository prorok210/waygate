import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{Ht as t,In as n,Mo as r,R as i,jo as a,n as o,po as s,pr as c,r as l}from"./iframe-BSG-BJGU.js";var u,d,f,p,m,h,g;function _(){return(_=e((()=>{a(),o(),i(),u=s(),r(),{expect:d,fn:f}=__STORYBOOK_MODULE_TEST__,p=l.meta({title:`UI/EmptyState`,component:t,args:{icon:(0,u.jsx)(c,{size:20}),title:`No cluster nodes registered`,description:`Register your first edge or exit node over the WireGuard overlay to start routing.`,primaryAction:{label:`Add Node`,leftIcon:(0,u.jsx)(n,{size:14}),onClick:f()},secondaryAction:{label:`Read Setup Guide`,onClick:f()}}}),m=p.story({play:async({canvas:e})=>{await d(e.getByRole(`heading`,{level:3,name:`No cluster nodes registered`})).toBeVisible()}}),h=p.story({args:{headingLevel:`h2`},play:async({canvas:e})=>{await d(e.getByRole(`heading`,{level:2,name:`No cluster nodes registered`})).toBeVisible()}}),g=[`Default`,`HeadingLevelH2`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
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