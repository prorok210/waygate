import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C82lhm2h.js";import{r as a,t as o}from"./handlers-B00IAite.js";import{n as s,t as c}from"./RotationStepper-MfP5mEp8.js";var l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),a(),s(),t(),{expect:l,fn:u}=__STORYBOOK_MODULE_TEST__,d={id:801,node_id:3,node_name:`exit-us-03`,provider_id:1,state:`planned`,old_ipv4:`203.0.113.77`,new_ipv4:`203.0.113.88`,old_ipv6:`2001:db8::77`,new_ipv6:`2001:db8::88`,error:``,plan:{allocate_ipv4:!1,domain:`exit-us-03.example.com`},rollback:null,created_at:`2026-12-02T14:35:00Z`,updated_at:`2026-12-02T14:56:00Z`},f=r.meta({title:`IP/RotationStepper`,component:c,parameters:{useMsw:!0},args:{rotation:d,showNodeLink:!1,onMutated:u()},beforeEach({msw:e}){e.use(...o)}}),p=f.story({play:async({canvas:e})=>{await l(e.getByRole(`button`,{name:`Run Pre-Cutover Gate`})).toBeVisible()}}),m=f.story({args:{rotation:{...d,state:`verifying`,rollback:{prior_ipv4:`203.0.113.77`}}},play:async({canvas:e})=>{await l(e.getByRole(`button`,{name:`Verify New IP & Complete`})).toBeVisible(),await l(e.getByRole(`button`,{name:`Rollback Rotation`})).toBeEnabled()}}),h=f.story({args:{rotation:{...d,state:`failed`,error:`New IP TCP probe failed after cutover`,rollback:{prior_ipv4:`203.0.113.77`}}},play:async({canvas:e})=>{await l(e.getByText(`New IP TCP probe failed after cutover`)).toBeVisible(),await l(e.getByRole(`button`,{name:`Rollback Rotation`})).toBeEnabled()}}),g=f.story({args:{rotation:{...d,state:`completed`}}}),_=[`Planned`,`Verifying`,`FailedWithRollback`,`Completed`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: 'Run Pre-Cutover Gate' })).toBeVisible();
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'verifying',
      rollback: { prior_ipv4: '203.0.113.77' },
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Rollback Rotation' })).toBeEnabled();
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'failed',
      error: 'New IP TCP probe failed after cutover',
      rollback: { prior_ipv4: '203.0.113.77' },
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('New IP TCP probe failed after cutover')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Rollback Rotation' })).toBeEnabled();
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    rotation: {
      ...BASE_ROTATION,
      state: 'completed',
    },
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{g as Completed,h as FailedWithRollback,p as Planned,m as Verifying,_ as __namedExportsOrder};