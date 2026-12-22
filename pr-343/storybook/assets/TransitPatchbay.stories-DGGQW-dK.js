import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DmvAXaAv.js";import{c as a,r as o}from"./fixtures-BzAWiTYN.js";import{a as s,n as c,t as l}from"./fixturesEntities-BWABlNUK.js";import{n as u,t as d}from"./TransitPatchbay-B8rx--4d.js";var f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D;function O(){return(O=e((()=>{n(),i(),s(),a(),u(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m={...o[1],id:20,name:`edge-ha-8443`,core_type:`haproxy`,core_config:{...o[1].core_config??{},default_listen_port:8443}},h={...l[1],id:10,name:`us-xray-default`,entry_port:0,hops:[{...l[1].hops[0],node_id:3,node_name:`exit-us-03`}]},g={...l[0],id:11,name:`eu-ha-8443-default`,entry_port:0,hops:[{...l[0].hops[0],node_id:20,node_name:`edge-ha-8443`},l[0].hops[1]]},_={chain_id:1,ok:!0,degraded:!1,status:`ok`,hops:[{hop_order:0,from_kind:`node`,from_node_id:2,from_node_name:`edge-eu-01`,from_gateway_id:null,from_gateway_name:null,to_kind:`node`,to_node_id:1,to_node_name:`core-de-02`,to_gateway_id:null,to_gateway_name:null,transit_family:`wg0`,target:`10.250.0.2:8444`,ok:!0,rtt_ms:14,skipped:!0},{hop_order:1,from_kind:`node`,from_node_id:1,from_node_name:`core-de-02`,from_gateway_id:null,from_gateway_name:null,to_kind:`gateway`,to_node_id:null,to_node_name:null,to_gateway_id:1,to_gateway_name:`gw-egress-01`,transit_family:`auto`,target:`203.0.113.55:443`,ok:!0,rtt_ms:21}],gateway_probe:{ok:!0,rtt_ms:28,egress_ip:`203.0.113.55`,probed_at:`2026-12-02T14:58:00Z`}},v={...o[2],id:21,name:`exit-us-sni-04`,core_type:`xray`,direct_port:8443,exit_sni_mux:!0,behind_sni_mux:!0},y={...h,id:12,name:`us-xray-snimux`,entry_port:0,hops:[{...l[1].hops[0],node_id:21,node_name:`exit-us-sni-04`}]},b=r.meta({title:`Chains/TransitPatchbay`,component:d,args:{chain:l[0],nodes:[...o,m,v],gateways:c,onInspect:p()}}),x=b.story({args:{chain:h},play:async({canvas:e,canvasElement:t})=>{await f(t.textContent).not.toMatch(/:Auto\b/i),await f(t.textContent).toContain(`:443 (default)`),await f(e.getByTestId(`hop-capsule-0`).textContent).toContain(`:443 (default)`)}}),S=b.story({args:{chain:y},play:async({canvas:e,canvasElement:t})=>{await f(t.textContent).toContain(`:443 (default)`),await f(e.getByTestId(`hop-capsule-0`).textContent).toContain(`:8443`)}}),C=b.story({args:{chain:g},play:async({canvasElement:e})=>{await f(e.textContent).toContain(`:8443 (default)`)}}),w=b.story({args:{chain:l[0],probeResult:_}}),T=b.story({args:{chain:g,modeOverride:`mobile`}}),E=b.story({globals:{locale:`ru`},args:{chain:h}}),D=[`XrayEntryDefaultPortZero`,`XraySniMuxEntry`,`HaproxyCustomDefaultPort`,`ExplicitPortWithProbeTelemetry`,`MobileLayout`,`RussianLocale`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: XRAY_DEFAULT_CHAIN,
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.textContent).not.toMatch(/:Auto\\b/i);
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvas.getByTestId('hop-capsule-0').textContent).toContain(':443 (default)');
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: XRAY_SNI_MUX_CHAIN,
  },
  play: async ({ canvas, canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvas.getByTestId('hop-capsule-0').textContent).toContain(':8443');
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: HAPROXY_DEFAULT_CHAIN,
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':8443 (default)');
  },
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: MOCK_CHAINS[0]!,
    probeResult: PROBE_RESULT,
  },
})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    chain: HAPROXY_DEFAULT_CHAIN,
    modeOverride: 'mobile',
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  args: {
    chain: XRAY_DEFAULT_CHAIN,
  },
})`,...E.input.parameters?.docs?.source}}}})))()}O();export{w as ExplicitPortWithProbeTelemetry,C as HaproxyCustomDefaultPort,T as MobileLayout,E as RussianLocale,x as XrayEntryDefaultPortZero,S as XraySniMuxEntry,D as __namedExportsOrder};