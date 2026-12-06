import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Dt as r,Ot as i,a,at as o,i as s,kt as c,n as l,ot as u,t as d,wt as f}from"./preview-DhfAGrUr.js";import{i as p,r as m}from"./is-common-asset-request-Bln-NyXz.js";import{n as h,t as g}from"./NodeIPAndProvidersTab-GWCLB8CC.js";async function _(e){await y(()=>{let t=e.querySelectorAll(`button[disabled][aria-busy="true"]`);v(t.length).toBe(0)}),await new Promise(e=>setTimeout(e,200))}var v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),p(),c(),d(),u(),r(),a(),h(),t(),{expect:v,waitFor:y,within:b}=__STORYBOOK_MODULE_TEST__,x=o(1),S=o(4),C=l.meta({title:`Nodes/NodeIPAndProvidersTab`,component:g,beforeEach({msw:e}){e.use(...s)},args:{detail:x}}),w=C.story({play:async({canvasElement:e})=>{await b(e).findByTestId(`node-cloud-status-card`),await _(e)}}),T=C.story({beforeEach({msw:e}){let t=f[1][2];e.use(i.get(`/api/v1/nodes/:id/provider-info`,()=>m.json({node_id:1,supported:!0,provider_id:1,provider_name:`hetzner-de`,provider_kind:`hetzner`,server_id:t.id,server:t,ipv4_drift:!0,ipv6_drift:!0,node_public_ipv4:x.node.public_ipv4,node_public_ipv6:x.node.public_ipv6})),...s)},play:async({canvasElement:e})=>{await b(e).findByText(/Node public IP differs from provider VM/i),await _(e)}}),E=C.story({args:{detail:S},play:async({canvasElement:e})=>{await _(e)}}),D=[`RunningWithDiscovery`,`DriftedOffVM`,`UnboundNode`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByTestId('node-cloud-status-card');
    await waitForButtonsSettled(canvasElement);
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
          node_public_ipv4: syncedDetail.node.public_ipv4,
          node_public_ipv6: syncedDetail.node.public_ipv6,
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
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: unboundDetail,
  },
  play: async ({ canvasElement }) => {
    await waitForButtonsSettled(canvasElement);
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{T as DriftedOffVM,w as RunningWithDiscovery,E as UnboundNode,D as __namedExportsOrder};