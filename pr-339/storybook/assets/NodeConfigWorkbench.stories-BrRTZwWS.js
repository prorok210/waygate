import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C82lhm2h.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{r as l,t as u}from"./handlers-B00IAite.js";import{c as d,r as f}from"./fixtures-CIl3XDD7.js";import{a as p,t as m}from"./fixturesEntities-BWABlNUK.js";import{n as h,o as g}from"./fixturesNodeDetail-CfndkvWJ.js";import{n as _,t as v}from"./NodeConfigWorkbench-mGQ9FnK5.js";function y(e,t=`xray`){let n=h(x.id);return[c.get(`/api/v1/nodes/${x.id}/config`,()=>o.json({...n,core_type:t,config_mode:`managed`,core_config:e})),...u]}var b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z;function B(){return(B=e((()=>{n(),s(),a(),i(),p(),d(),g(),l(),_(),t(),{fn:b}=__STORYBOOK_MODULE_TEST__,x=f[0],S={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],tls_reject_unknown_sni:!0,cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`],xhttp_host:`dl-cdn.example.com`,xhttp_path:`/dl`}},C={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`,tls_alpn:[`h2`],xhttp_download:{enabled:!0,target_mode:`node`,node_id:f[1]?.id??2,port:443}},w={client_transport:`vision`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`},T=r.meta({title:`Nodes/NodeConfigWorkbench`,component:v,parameters:{useMsw:!0},beforeEach({msw:e}){e.use(...u)},args:{nodeId:x.id,agentAddr:x.agent_addr,node:x,chains:m,nodes:f,onDirtyChange:b(),onSaveSuccess:b()}}),E=T.story({}),D=T.story({beforeEach({msw:e}){e.use(...y(S))},args:{node:{...x,core_config:S}}}),O=T.story({beforeEach({msw:e}){e.use(...y(C))},args:{node:{...x,public_domain:``,core_config:C}}}),k=T.story({beforeEach({msw:e}){e.use(...y(w))},args:{node:{...x,client_transport:`vision`,core_config:w}}}),A={log_level:`warn`,transit_port:8444,transit_transport:`vision`,reality_mode:`self_steal`,reality_sni:`cdn.example.com`,cover_tls_port:9443,domain_strategy:`auto`,block_private_ips:`auto`,sniff:!0,client_inbounds:[{tag:`hy2-8443`,protocol:`hysteria2`,port:8443,security_mode:`tls`,tls_cert_file:`/etc/sing-box/cert.pem`,tls_key_file:`/etc/sing-box/key.pem`,tls_sni:`hy2.example.com`,port_hopping:`20000-20020`,obfs:`salamander`},{tag:`anytls-10443`,protocol:`anytls`,port:10443,security_mode:`tls`,tls_cert_file:`/etc/sing-box/cert.pem`,tls_key_file:`/etc/sing-box/key.pem`,tls_sni:`any.example.com`,min_idle_session:5}]},j=T.story({beforeEach({msw:e}){e.use(...y(A,`singbox`))},args:{initialDriver:`singbox`,node:{...x,core_type:`singbox`,core_config:A}}}),M={...A,reality_mode:`external`,reality_sni:`cdn.example.com`,reality_dest:`cdn.example.com:443`,cover_tls_port:0},N=T.story({beforeEach({msw:e}){e.use(...y(M,`singbox`))},args:{initialDriver:`singbox`,node:{...x,core_type:`singbox`,reality_mode:`external`,reality_sni:`cdn.example.com`,reality_dest:`cdn.example.com:443`,cover_tls_port:0,core_config:M}}}),P={...A,reality_mode:`self_steal`,reality_sni:`198.51.100.1`,cover_tls_port:10085},F=T.story({beforeEach({msw:e}){e.use(...y(P,`singbox`))},args:{initialDriver:`singbox`,node:{...x,core_type:`singbox`,reality_mode:`self_steal`,reality_sni:`198.51.100.1`,cover_tls_port:10085,core_config:P}}}),I=T.story({beforeEach({msw:e}){e.use(...y({log_level:`warn`,transit_port:8444},`singbox`))},args:{initialDriver:`singbox`,node:{...x,core_type:`singbox`,core_config:{log_level:`warn`,transit_port:8444}}}}),L=T.story({globals:{locale:`ru`},beforeEach({msw:e}){e.use(...y(A,`singbox`))},args:{initialDriver:`singbox`,node:{...x,core_type:`singbox`,core_config:A}}}),R=T.story({globals:{locale:`ru`},beforeEach({msw:e}){e.use(...y(S))},args:{node:{...x,core_config:S}}}),z=[`DefaultReality`,`TlsCdnAndExplicitSplit`,`NoneLoopbackWithNodeSplit`,`NoneVisionIncompatible`,`SingboxMultiprotocol`,`SingboxExternalReality`,`SingboxRealityValidationError`,`SingboxEmptyInbounds`,`SingboxRussianLocale`,`RussianLocaleTlsSplit`],E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...k.input.parameters?.docs?.source}}},j.input.parameters={...j.input.parameters,docs:{...j.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(singboxConfig, 'singbox'));
  },
  args: {
    initialDriver: 'singbox',
    node: { ...primaryNode, core_type: 'singbox', core_config: singboxConfig },
  },
})`,...j.input.parameters?.docs?.source}}},N.input.parameters={...N.input.parameters,docs:{...N.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(singboxExternalRealityConfig, 'singbox'));
  },
  args: {
    initialDriver: 'singbox',
    node: {
      ...primaryNode,
      core_type: 'singbox',
      reality_mode: 'external',
      reality_sni: 'cdn.example.com',
      reality_dest: 'cdn.example.com:443',
      cover_tls_port: 0,
      core_config: singboxExternalRealityConfig,
    },
  },
})`,...N.input.parameters?.docs?.source}}},F.input.parameters={...F.input.parameters,docs:{...F.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(singboxRealityValidationErrorConfig, 'singbox'));
  },
  args: {
    initialDriver: 'singbox',
    node: {
      ...primaryNode,
      core_type: 'singbox',
      reality_mode: 'self_steal',
      reality_sni: '198.51.100.1',
      cover_tls_port: 10085,
      core_config: singboxRealityValidationErrorConfig,
    },
  },
})`,...F.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler({ log_level: 'warn', transit_port: 8444 }, 'singbox'));
  },
  args: {
    initialDriver: 'singbox',
    node: { ...primaryNode, core_type: 'singbox', core_config: { log_level: 'warn', transit_port: 8444 } },
  },
})`,...I.input.parameters?.docs?.source}}},L.input.parameters={...L.input.parameters,docs:{...L.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(singboxConfig, 'singbox'));
  },
  args: {
    initialDriver: 'singbox',
    node: { ...primaryNode, core_type: 'singbox', core_config: singboxConfig },
  },
})`,...L.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  beforeEach({ msw }) {
    msw.use(...withCoreConfigHandler(tlsSplitConfig));
  },
  args: {
    node: { ...primaryNode, core_config: tlsSplitConfig },
  },
})`,...R.input.parameters?.docs?.source}}}})))()}B();export{E as DefaultReality,O as NoneLoopbackWithNodeSplit,k as NoneVisionIncompatible,R as RussianLocaleTlsSplit,I as SingboxEmptyInbounds,N as SingboxExternalReality,j as SingboxMultiprotocol,F as SingboxRealityValidationError,L as SingboxRussianLocale,D as TlsCdnAndExplicitSplit,z as __namedExportsOrder};