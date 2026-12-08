import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Ft as r,It as i,Lt as a,Mt as o,a as s,i as c,mt as l,n as u,pt as d,t as f}from"./preview-TDBMn0s1.js";import{i as p,r as m}from"./is-common-asset-request-Bln-NyXz.js";import{n as h,t as g}from"./NodeIPAndProvidersTab-B37zxart.js";async function _(e){await y(()=>{let t=e.querySelectorAll(`button[disabled][aria-busy="true"]`);v(t.length).toBe(0)}),await new Promise(e=>setTimeout(e,200))}var v,y,b,x,S,C,w,T,E,D,O,k,A;function j(){return(j=e((()=>{n(),p(),a(),f(),l(),r(),s(),h(),t(),{expect:v,waitFor:y,within:b}=__STORYBOOK_MODULE_TEST__,x=d(1),S=d(3),C=d(4),w=u.meta({title:`Nodes/NodeIPAndProvidersTab`,component:g,parameters:{layout:`padded`},beforeEach({msw:e}){e.use(...c)},args:{detail:x}}),T=w.story({play:async({canvasElement:e})=>{let t=b(e);await v(await t.findByRole(`button`,{name:`Change IP`})).toBeEnabled(),await v(t.getByRole(`button`,{name:`Run IP Check`})).toBeEnabled(),await t.findByTestId(`node-cloud-status-card`),await _(e)}}),E=w.story({args:{detail:S},play:async({canvasElement:e})=>{let t=b(e);await v(await t.findByRole(`button`,{name:`Verify New IP & Complete`})).toBeVisible(),await v(t.getByRole(`button`,{name:`Change IP`})).toBeDisabled(),await _(e)}}),D=w.story({beforeEach({msw:e}){let t=o[1][2];e.use(i.get(`/api/v1/nodes/:id/provider-info`,()=>m.json({node_id:1,supported:!0,provider_id:1,provider_name:`hetzner-de`,provider_kind:`hetzner`,server_id:t.id,server:t,ipv4_drift:!0,ipv6_drift:!0,node_public_ipv4:x.node.public_ipv4,node_public_ipv6:x.node.public_ipv6})),...c)},play:async({canvasElement:e})=>{await b(e).findByText(/Node public IP differs from provider VM/i),await _(e)}}),O=w.story({args:{detail:C},play:async({canvasElement:e})=>{await _(e)}}),k=w.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await b(e).findByTestId(`node-cloud-status-card`),await _(e)}}),A=[`DefaultBoundNode`,`ActiveRotationAndFailingProbe`,`DriftedOffVM`,`UnboundManualNode`,`RussianLocale`],T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Change IP' })).toBeEnabled();
    await expect(canvas.getByRole('button', { name: 'Run IP Check' })).toBeEnabled();
    await canvas.findByTestId('node-cloud-status-card');
    await waitForButtonsSettled(canvasElement);
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: detail3,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByRole('button', { name: 'Verify New IP & Complete' })).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Change IP' })).toBeDisabled();
    await waitForButtonsSettled(canvasElement);
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const offSrv = MOCK_CLOUD_SERVERS[1]![2]!;
    msw.use(
      http.get('/api/v1/nodes/:id/provider-info', () =>
        HttpResponse.json({
          node_id: 1,
          supported: true,
          provider_id: 1,
          provider_name: 'hetzner-de',
          provider_kind: 'hetzner',
          server_id: offSrv.id,
          server: offSrv,
          ipv4_drift: true,
          ipv6_drift: true,
          node_public_ipv4: detail1.node.public_ipv4,
          node_public_ipv6: detail1.node.public_ipv6,
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByText(/Node public IP differs from provider VM/i);
    await waitForButtonsSettled(canvasElement);
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: unboundDetail,
  },
  play: async ({ canvasElement }) => {
    await waitForButtonsSettled(canvasElement);
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByTestId('node-cloud-status-card');
    await waitForButtonsSettled(canvasElement);
  },
})`,...k.input.parameters?.docs?.source}}}})))()}j();export{E as ActiveRotationAndFailingProbe,T as DefaultBoundNode,D as DriftedOffVM,k as RussianLocale,O as UnboundManualNode,A as __namedExportsOrder};