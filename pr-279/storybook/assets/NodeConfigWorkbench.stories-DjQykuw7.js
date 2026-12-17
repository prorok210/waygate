import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Ft as r,Pt as i,St as a,Tt as o,a as s,i as c,n as l,t as u}from"./preview-ByRFCLAr.js";import{i as d,l as f,m as p,u as m}from"./fixtures-s7_lKReF.js";import{i as h,r as g}from"./is-common-asset-request-Bln-NyXz.js";import{n as _,t as v}from"./NodeConfigWorkbench-DftSgNtE.js";function y(e){let t=a(x.id);return[...c,i.get(`/api/v1/nodes/${x.id}/config`,()=>g.json({...t,core_type:`xray`,config_mode:`managed`,core_config:e}))]}var b,x,S,C,w,T,E,D,O,k,A,j;function M(){return(M=e((()=>{n(),r(),h(),u(),p(),f(),o(),s(),_(),t(),{fn:b}=__STORYBOOK_MODULE_TEST__,x=d[0],S={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],tls_reject_unknown_sni:!0,cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`],xhttp_host:`dl-cdn.example.com`,xhttp_path:`/dl`}},C={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`,tls_alpn:[`h2`],xhttp_download:{enabled:!0,target_mode:`node`,node_id:d[1]?.id??2,port:443}},w={client_transport:`vision`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`},T=l.meta({title:`Nodes/NodeConfigWorkbench`,component:v,beforeEach({msw:e}){e.use(...c)},args:{nodeId:x.id,agentAddr:x.agent_addr,node:x,chains:m,nodes:d,onDirtyChange:b(),onSaveSuccess:b()}}),E=T.story({}),D=T.story({beforeEach({msw:e}){e.use(...y(S))},args:{node:{...x,core_config:S}}}),O=T.story({beforeEach({msw:e}){e.use(...y(C))},args:{node:{...x,public_domain:``,core_config:C}}}),k=T.story({beforeEach({msw:e}){e.use(...y(w))},args:{node:{...x,client_transport:`vision`,core_config:w}}}),A=T.story({globals:{locale:`ru`},beforeEach({msw:e}){e.use(...y(S))},args:{node:{...x,core_config:S}}}),j=[`DefaultReality`,`TlsCdnAndExplicitSplit`,`NoneLoopbackWithNodeSplit`,`NoneVisionIncompatible`,`RussianLocaleTlsSplit`],E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(tlsSplitConfig));
  },
  args: {
    node: { ...primaryNode, core_config: tlsSplitConfig },
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(noneLoopbackNodeSplitConfig));
  },
  args: {
    node: { ...primaryNode, public_domain: '', core_config: noneLoopbackNodeSplitConfig },
  },
})`,...O.input.parameters?.docs?.source}}},k.input.parameters={...k.input.parameters,docs:{...k.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(noneVisionErrorConfig));
  },
  args: {
    node: { ...primaryNode, client_transport: 'vision', core_config: noneVisionErrorConfig },
  },
})`,...k.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(tlsSplitConfig));
  },
  args: {
    node: { ...primaryNode, core_config: tlsSplitConfig },
  },
})`,...A.input.parameters?.docs?.source}}}})))()}M();export{E as DefaultReality,O as NoneLoopbackWithNodeSplit,k as NoneVisionIncompatible,A as RussianLocaleTlsSplit,D as TlsCdnAndExplicitSplit,j as __namedExportsOrder};