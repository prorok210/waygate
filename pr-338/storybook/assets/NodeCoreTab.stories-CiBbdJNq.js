import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BxyNnilM.js";import{n as a,t as o}from"./http-response-BkOidJ8Q.js";import{n as s,t as c}from"./http-T9733LiY.js";import{r as l,t as u}from"./handlers-D5Al2w4s.js";import{c as d,r as f}from"./fixtures-CIl3XDD7.js";import{a as p,t as m}from"./fixturesEntities-BWABlNUK.js";import{n as h,o as g,r as _}from"./fixturesNodeDetail-Nud7nZM1.js";import{n as v,t as y}from"./NodeCoreTab-Bj-mDufL.js";var b,x,S,C,w,T,E,D,O,k,A,j,M,N,P,F,I,L,R,z,B,V,H,U,W;function G(){return(G=e((()=>{n(),s(),a(),i(),p(),d(),g(),l(),v(),t(),{fn:b}=__STORYBOOK_MODULE_TEST__,x=_(1),S=_(2),C=r.meta({title:`Nodes/NodeCoreTab`,component:y,parameters:{useMsw:!0},beforeEach({msw:e}){e.use(...u)},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,installed_cores:[{type:`xray`,available:!0,version:`25.5.1`,service_active:!0,managed:!0},{type:`haproxy`,available:!1,service_active:!1,managed:!1}]}},chains:m,nodes:f,activatingCore:null,coreSwitchPending:!1,syncPending:!1,restartPending:!1,coreInstallStatus:null,coreInstallActive:!1,onActivateCore:b(),onDeactivateCore:b(),onSync:b(),onRestart:b(),onOpenXrayInstall:b(),onDismissCoreInstall:b(),onDirtyChange:b()}}),w=C.story({}),T=C.story({args:{coreInstallActive:!0,coreInstallStatus:{job_id:`inst-core-tab-1`,core_type:`xray`,state:`testing`,version:`v25.6.0`,previous_version:`v25.5.1`,progress_pct:72}}}),E=C.story({args:{detail:{...S,node:{...S.node,core_type:`haproxy`,core_configured:!0,core_running:!0,last_core_version:`2.8.5`,installed_cores:[{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!0,managed:!1},{type:`xray`,available:!1,service_active:!1,managed:!1}]}}}}),D=C.story({args:{detail:{...x,node:{...x.node,core_type:`none`,core_configured:!1,core_running:!1,installed_cores:[{type:`xray`,available:!1,service_active:!1,managed:!1},{type:`haproxy`,available:!0,version:`2.8.5`,service_active:!1,managed:!1}]}}}}),O=C.story({globals:{locale:`ru`}}),k={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],tls_reject_unknown_sni:!0,cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`]}},A=C.story({beforeEach({msw:e}){let t=h(1);e.use(c.get(`/api/v1/nodes/1/config`,()=>o.json({...t,core_config:k})),...u)},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,core_config:k,client_inbounds:void 0}}}}),j={client_transport:`xhttp`,transit_transport:`xhttp`,security_mode:`none`,none_listen_addr:`127.0.0.1`,tls_sni:`tunnel.example.com`,tls_alpn:[`h2`],cdn_host:`edge-tunnel.example.com`,cdn_port:443,xhttp_download:{enabled:!0,target_mode:`node`,node_id:2}},M=C.story({beforeEach({msw:e}){let t=h(1);e.use(c.get(`/api/v1/nodes/1/config`,()=>o.json({...t,core_config:j})),...u)},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,core_config:j,client_inbounds:void 0}}}}),N={log_level:`warn`,transit_port:8444,transit_transport:`vision`,reality_mode:`self_steal`,reality_sni:`cdn.example.com`,cover_tls_port:9443,domain_strategy:`auto`,block_private_ips:`auto`,sniff:!0,client_inbounds:[{tag:`hy2-8443`,label:`Hysteria2 Edge`,protocol:`hysteria2`,port:8443,security_mode:`tls`,tls_cert_file:`/etc/sing-box/cert.pem`,tls_key_file:`/etc/sing-box/key.pem`,tls_sni:`hy2.example.com`,port_hopping:`20000-20020`,obfs:`salamander`,up_mbps:100,down_mbps:200},{tag:`tuic-9443`,label:`TUIC v5 Backup`,protocol:`tuic`,port:9443,security_mode:`tls`,tls_cert_file:`/etc/sing-box/cert.pem`,tls_key_file:`/etc/sing-box/key.pem`,tls_sni:`tuic.example.com`,congestion_control:`bbr`,zero_rtt_handshake:!0}]},P=[c.get(`/api/v1/nodes/1/config`,()=>{let e=h(1);return o.json({...e,core_type:`singbox`,core_config:N,rendered_config:JSON.stringify({log:{level:`warn`},inbounds:[{type:`hysteria2`,tag:`client-in-hy2-8443`}]},null,2)})}),...u],F={onOpenSingboxInstall:b(),detail:{...x,node:{...x.node,core_type:`singbox`,core_configured:!0,core_running:!0,last_core_version:`1.12.0`,installed_cores:[{type:`singbox`,available:!0,version:`1.12.0`,service_active:!0,managed:!0}],core_config:N}}},I=C.story({beforeEach({msw:e}){e.use(...P)},args:F}),L={...N,reality_mode:`external`,reality_sni:`cdn.example.com`,reality_dest:`cdn.example.com:443`,cover_tls_port:0},R=C.story({beforeEach({msw:e}){e.use(c.get(`/api/v1/nodes/1/config`,()=>{let e=h(1);return o.json({...e,core_type:`singbox`,core_config:L,rendered_config:JSON.stringify({log:{level:`warn`},inbounds:[{type:`hysteria2`,tag:`client-in-hy2-8443`}]},null,2)})}),...u)},args:{...F,detail:{...F.detail,node:{...F.detail.node,reality_mode:`external`,reality_sni:`cdn.example.com`,reality_dest:`cdn.example.com:443`,cover_tls_port:0,core_config:L}}}}),z=C.story({beforeEach({msw:e}){e.use(...P)},args:F,globals:{locale:`ru`}}),B={...N,client_inbounds:[{tag:`hy2-443`,label:`Hysteria2 ACME`,protocol:`hysteria2`,port:443,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_acme_challenge:`dns01`,tls_sni:`hy2.example.com`},{tag:`anytls-9443`,label:`AnyTLS ALPN`,protocol:`anytls`,port:9443,security_mode:`tls`,tls_cert_source:`managed_acme`,tls_acme_challenge:`tls_alpn01`,tls_sni:`any.example.com`}]},V=C.story({beforeEach({msw:e}){let t=h(1);e.use(c.get(`/api/v1/nodes/1/config`,()=>o.json({...t,core_type:`singbox`,core_config:B,rendered_config:JSON.stringify({log:{level:`warn`},inbounds:[{type:`hysteria2`,tag:`client-in-hy2-443`}]},null,2)})),c.get(`/api/v1/nodes/1/tls-certs`,()=>o.json({items:[{id:501,node_id:1,domain:`hy2.example.com`,challenge_type:`dns01`,dns_provider_id:2,status:`valid`,not_after:`2026-09-30T00:00:00Z`,issuer:`Let's Encrypt`,has_cert:!0,created_at:`2026-06-01T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`},{id:502,node_id:1,domain:`any.example.com`,challenge_type:`tls_alpn01`,status:`expiring`,not_after:`2026-06-25T00:00:00Z`,issuer:`Let's Encrypt`,has_cert:!0,created_at:`2026-03-25T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`}]})),...u)},args:{...F,detail:{...F.detail,node:{...F.detail.node,core_config:B}}}}),H={client_transport:`xhttp`,transit_transport:`grpc`,transit_port:8444,transit_grpc_service_name:`TransitEdgeSvc`,transit_security_mode:`tls`,transit_tls_cert_source:`managed_acme`,transit_tls_acme_challenge:`dns01`,transit_sni:`tr-edge.example.com`,transit_alpn:[`h2`],transit_cdn_host:`cdn-tr.example.com`,transit_cdn_port:443},U=C.story({beforeEach({msw:e}){let t=h(1);e.use(c.get(`/api/v1/nodes/1/config`,()=>o.json({...t,core_config:H})),...u)},args:{detail:{...x,node:{...x.node,core_type:`xray`,core_configured:!0,core_running:!0,last_core_version:`25.5.1`,core_config:H,client_inbounds:void 0}}}}),W=[`ActiveXray`,`ActiveXrayWithInstallProgress`,`ActiveHAProxy`,`UnconfiguredCoreSetup`,`RussianLocale`,`ActiveXrayTlsCdnSplit`,`ActiveXrayNoneLoopback`,`ActiveSingbox`,`ActiveSingboxExternalReality`,`ActiveSingboxRussian`,`ActiveSingboxManagedAcme`,`ActiveXrayFlexibleGrpcTls`],w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({})`,...w.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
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
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: tlsSplitCoreConfig }),
      ),
      ...handlers,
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
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: noneLoopbackCoreConfig }),
      ),
      ...handlers,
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
})`,...M.input.parameters?.docs?.source}}},I.input.parameters={...I.input.parameters,docs:{...I.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...singboxMswHandlers);
  },
  args: singboxStoryArgs,
})`,...I.input.parameters?.docs?.source}}},R.input.parameters={...R.input.parameters,docs:{...R.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/nodes/1/config', () => {
        const snap = buildMockNodeConfig(1)!;
        return HttpResponse.json({
          ...snap,
          core_type: 'singbox',
          core_config: singboxExternalRealityConfig,
          rendered_config: JSON.stringify(
            { log: { level: 'warn' }, inbounds: [{ type: 'hysteria2', tag: 'client-in-hy2-8443' }] },
            null,
            2,
          ),
        });
      }),
      ...handlers,
    );
  },
  args: {
    ...singboxStoryArgs,
    detail: {
      ...singboxStoryArgs.detail,
      node: {
        ...singboxStoryArgs.detail.node,
        reality_mode: 'external',
        reality_sni: 'cdn.example.com',
        reality_dest: 'cdn.example.com:443',
        cover_tls_port: 0,
        core_config: singboxExternalRealityConfig,
      },
    },
  },
})`,...R.input.parameters?.docs?.source}}},z.input.parameters={...z.input.parameters,docs:{...z.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(...singboxMswHandlers);
  },
  args: singboxStoryArgs,
  globals: {
    locale: 'ru',
  },
})`,...z.input.parameters?.docs?.source}}},V.input.parameters={...V.input.parameters,docs:{...V.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({
          ...snap,
          core_type: 'singbox',
          core_config: singboxManagedAcmeConfig,
          rendered_config: JSON.stringify(
            { log: { level: 'warn' }, inbounds: [{ type: 'hysteria2', tag: 'client-in-hy2-443' }] },
            null,
            2,
          ),
        }),
      ),
      http.get('/api/v1/nodes/1/tls-certs', () =>
        HttpResponse.json({
          items: [
            {
              id: 501,
              node_id: 1,
              domain: 'hy2.example.com',
              challenge_type: 'dns01',
              dns_provider_id: 2,
              status: 'valid',
              not_after: '2026-09-30T00:00:00Z',
              issuer: "Let's Encrypt",
              has_cert: true,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
            {
              id: 502,
              node_id: 1,
              domain: 'any.example.com',
              challenge_type: 'tls_alpn01',
              status: 'expiring',
              not_after: '2026-06-25T00:00:00Z',
              issuer: "Let's Encrypt",
              has_cert: true,
              created_at: '2026-03-25T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  args: {
    ...singboxStoryArgs,
    detail: {
      ...singboxStoryArgs.detail,
      node: {
        ...singboxStoryArgs.detail.node,
        core_config: singboxManagedAcmeConfig,
      },
    },
  },
})`,...V.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    const snap = buildMockNodeConfig(1)!;
    msw.use(
      http.get('/api/v1/nodes/1/config', () =>
        HttpResponse.json({ ...snap, core_config: flexibleGrpcTlsConfig }),
      ),
      ...handlers,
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
        core_config: flexibleGrpcTlsConfig,
        client_inbounds: undefined,
      },
    },
  },
})`,...U.input.parameters?.docs?.source}}}})))()}G();export{E as ActiveHAProxy,I as ActiveSingbox,R as ActiveSingboxExternalReality,V as ActiveSingboxManagedAcme,z as ActiveSingboxRussian,w as ActiveXray,U as ActiveXrayFlexibleGrpcTls,M as ActiveXrayNoneLoopback,A as ActiveXrayTlsCdnSplit,T as ActiveXrayWithInstallProgress,O as RussianLocale,D as UnconfiguredCoreSetup,W as __namedExportsOrder};