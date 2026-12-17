import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Ct as r,Ft as i,Pt as a,St as o,Tt as s,a as c,i as l,n as u,t as d}from"./preview-Cv3HMf0_.js";import{i as f,l as p,m,u as h}from"./fixtures-s7_lKReF.js";import{i as g,r as _}from"./is-common-asset-request-Bln-NyXz.js";import{n as v,t as y}from"./NodeCoreTab-GNjsLkCa.js";var b,x,S,C,w,T,E,D,O,k,A,j,M,N;function P(){return(P=e((()=>{n(),i(),g(),d(),m(),p(),s(),c(),v(),t(),{fn:b}=__STORYBOOK_MODULE_TEST__,x=r(1),S=r(2),C=u.meta({title:`Nodes/NodeCoreTab`,component:y,beforeEach({msw:e}){e.use(...l)},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!0,managed:!0},{type:`haproxy`,available:!1,service_active:!1,managed:!1}]}},chains:h,nodes:f,activatingCore:null,coreSwitchPending:!1,syncPending:!1,restartPending:!1,coreInstallStatus:null,coreInstallActive:!1,onActivateCore:b(),onDeactivateCore:b(),onSync:b(),onRestart:b(),onOpenXrayInstall:b(),onDismissCoreInstall:b(),onDirtyChange:b()}}),w=C.story({}),T=C.story({args:{coreInstallActive:!0,coreInstallStatus:{job_id:`inst-core-tab-1`,core_type:`xray`,state:`testing`,version:`v25.6.0`,previous_version:`v25.5.1`,progress_pct:72}}}),E=C.story({args:{detail:{...S,node:{...S.node,core_type:`haproxy`,core_configured:!0,core_running:!0,last_core_version:`2.8.5`,installed_cores:[{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!0,managed:!1},{type:`xray`,available:!1,service_active:!1,managed:!1}]}}}}),D=C.story({args:{detail:{...x,node:{...x.node,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!1,service_active:!1,managed:!1},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1}]}}}}),O=C.story({globals:{locale:`ru`}}),k={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],tls_reject_unknown_sni:!0,cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`]}},A=C.story({beforeEach({msw:e}){let t=o(1);e.use(...l,a.get(`/api/v1/nodes/1/config`,()=>_.json({...t,core_config:k})))},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,core_config:k,client_inbounds:void 0}}}}),j={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`,tls_sni:`tunnel.example.com`,tls_alpn:[`h2`],cdn_host:`edge-tunnel.example.com`,cdn_port:443,xhttp_download:{enabled:!0,target_mode:`node`,node_id:2}},M=C.story({beforeEach({msw:e}){let t=o(1);e.use(...l,a.get(`/api/v1/nodes/1/config`,()=>_.json({...t,core_config:j})))},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,core_config:j,client_inbounds:void 0}}}}),N=[`ActiveXray`,`ActiveXrayWithInstallProgress`,`ActiveHAProxy`,`UnconfiguredCoreSetup`,`RussianLocale`,`ActiveXrayTlsCdnSplit`,`ActiveXrayNoneLoopback`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    coreInstallActive: true,
    coreInstallStatus: {
      job_id: 'inst-core-tab-1',
      core_type: 'xray',
      state: 'testing',
      version: 'v25.6.0',
      previous_version: 'v25.5.1',
      progress_pct: 72,
    },
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: true,
        last_core_version: '2.8.5',
        installed_cores: [
          { type: 'haproxy', available: true, version: '2.8.5', service_active: true, managed: false },
          { type: 'xray', available: false, service_active: false, managed: false },
        ],
      },
    },
  },
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        installed_cores: [
          { type: 'xray', available: false, service_active: false, managed: false },
          { type: 'haproxy', available: true, version: '2.8.5', service_active: false, managed: false },
        ],
      },
    },
  },
})`,...D.input.parameters?.docs?.source}}},O.input.parameters={...O.input.parameters,docs:{...O.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...O.input.parameters?.docs?.source}}},A.input.parameters={...A.input.parameters,docs:{...A.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      ...handlers,
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: tlsSplitCoreConfig }),
      ),
    );
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        core_config: tlsSplitCoreConfig,
        client_inbounds: undefined,
      },
    },
  },
})`,...A.input.parameters?.docs?.source}}},M.input.parameters={...M.input.parameters,docs:{...M.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      ...handlers,
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: noneLoopbackCoreConfig }),
      ),
    );
  },
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'xray',
        core_configured: true,
        core_running: true,
        last_core_version: '25.5.1',
        core_config: noneLoopbackCoreConfig,
        client_inbounds: undefined,
      },
    },
  },
})`,...M.input.parameters?.docs?.source}}}})))()}P();export{E as ActiveHAProxy,w as ActiveXray,M as ActiveXrayNoneLoopback,A as ActiveXrayTlsCdnSplit,T as ActiveXrayWithInstallProgress,O as RussianLocale,D as UnconfiguredCoreSetup,N as __namedExportsOrder};