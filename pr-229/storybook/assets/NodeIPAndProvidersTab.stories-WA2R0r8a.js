import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{U as r,W as i,a,i as o,n as s,t as c}from"./preview-BZ09-1jd.js";import{n as l,t as u}from"./NodeIPAndProvidersTab-DwC0hDsn.js";var d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),c(),a(),i(),l(),t(),{expect:d}=__STORYBOOK_MODULE_TEST__,f=r(1),p=r(3),m=s.meta({title:`Nodes/NodeIPAndProvidersTab`,component:u,parameters:{layout:`padded`},beforeEach({msw:e}){e.use(...o)},args:{detail:f}}),h=m.story({play:async({canvas:e})=>{await d(await e.findByRole(`button`,{name:`Change IP`})).toBeEnabled(),await d(e.getByRole(`button`,{name:`Run IP Check`})).toBeEnabled()}}),g=m.story({args:{detail:p},play:async({canvas:e})=>{await d(await e.findByRole(`button`,{name:`Verify New IP & Complete`})).toBeVisible(),await d(e.getByRole(`button`,{name:`Change IP`})).toBeDisabled()}}),_=m.story({args:{detail:{...f,node:{...f.node,ip_provider_id:null,dns_provider_id:null},ip_provider:null,dns_provider:null}}}),v=m.story({globals:{locale:`ru`}}),y=[`DefaultBoundNode`,`ActiveRotationAndFailingProbe`,`UnboundManualNode`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Change IP' })).toBeEnabled();
    await expect(canvas.getByRole('button', { name: 'Run IP Check' })).toBeEnabled();
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Change IP' })).toBeDisabled();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...detail1,
      node: { ...detail1.node, ip_provider_id: null, dns_provider_id: null },
      ip_provider: null,
      dns_provider: null,
    },
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{g as ActiveRotationAndFailingProbe,h as DefaultBoundNode,v as RussianLocale,_ as UnboundManualNode,y as __namedExportsOrder};