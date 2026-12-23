import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DmTBmwLS.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./useQuery-BTX-b5XZ.js";import{mt as c,q as l,t as u,y as d}from"./ui-5WkNv0h8.js";import{Ii as f,O as ee,U as p,m,t as h}from"./i18n-BGq_QgB0.js";import{i as g,o as te,s as ne,t as _}from"./auth-Cf6ScQMc.js";import{n as re,t as v}from"./http-response-BkOidJ8Q.js";import{n as ie,t as y}from"./http-T9733LiY.js";import{n as ae,t as oe}from"./delay-By76GLbV.js";import{r as se,t as b}from"./handlers-CcFwkTKJ.js";import{c as x,d as S}from"./fixtures-Ub8nGYq_.js";import{D as C,M as w}from"./queryKeys-0MpbPtBJ.js";import{n as T}from"./auth.queries-CMMg0GuU.js";import{r as E,t as D}from"./settings.queries-BBWhzjAq.js";function O(){let{isOperator:e}=ne(),{t}=m(),n=o({...E.proxyCheck(),enabled:e}),r=o({...E.encryptionHealth(),enabled:e}),i=n.error?{code:n.error instanceof w?n.error.code:void 0,message:n.error instanceof w?n.error.error:t(`settings.system.proxyCheck.loadError`)}:null,a=r.error?{code:r.error instanceof w?r.error.code:void 0,message:r.error instanceof w?r.error.error:t(`settings.system.encryptionHealth.loadError`)}:null;return{isOperator:e,proxyCheck:n.data,isProxyCheckLoading:n.isLoading&&!n.data,isProxyCheckRefreshing:n.isFetching&&!!n.data,proxyCheckError:i,refreshProxyCheck:()=>void n.refetch(),encryptionHealth:r.data,isEncryptionLoading:r.isLoading&&!r.data,isEncryptionRefreshing:r.isFetching&&!!r.data,encryptionError:a,refreshEncryptionHealth:()=>void r.refetch()}}function k(){return(k=e((()=>{s(),C(),h(),_(),D()})))()}function A(){let{health:e}=te(),{t}=m(),n=o({...T.health(),initialData:e??void 0}),r=o({...E.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof w?n.error.code:void 0,message:n.error instanceof w?n.error.error:t(`settings.system.healthLoadError`)}:null,s=r.data,c=r.error?{code:r.error instanceof w?r.error.code:void 0,message:r.error instanceof w?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=s&&s.pool.max_conns>0?Math.min(100,Math.round(s.pool.acquired_conns/s.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:s,isDatabaseHealthy:s?.status===`ok`,isDatabaseLoading:r.isLoading&&!s,isDatabaseRefreshing:r.isFetching&&!!s,databaseError:c,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function j(){return(j=e((()=>{s(),C(),h(),_(),D()})))()}function M({data:e,loading:t,refreshing:n,error:r,onRefresh:i}){let{t:a}=m(),o=e=>{switch(e){case`cipher_unavailable`:return a(`settings.system.encryptionHealth.warnings.cipher_unavailable`);case`legacy_v1_present`:return a(`settings.system.encryptionHealth.warnings.legacy_v1_present`);case`strict_v2_disabled`:return a(`settings.system.encryptionHealth.warnings.strict_v2_disabled`);case`multiple_keyring_keys`:return a(`settings.system.encryptionHealth.warnings.multiple_keyring_keys`);default:return e}},s=e?.status===`ok`,u=e?.warnings??[],h=e?Object.entries(e.legacy_v1_by_column??{}).filter(([,e])=>e>0):[];return(0,N.jsxs)(`section`,{"aria-labelledby":`system-encryption-health-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,N.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,N.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,N.jsx)(`h2`,{id:`system-encryption-health-heading`,className:`type-heading-display text-fg`,children:a(`settings.system.encryptionHealth.heading`)}),(0,N.jsx)(`p`,{className:`type-body text-fg-secondary`,children:a(`settings.system.encryptionHealth.description`)})]}),(0,N.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[e?(0,N.jsx)(d,{variant:s?`up`:`degraded`,label:a(s?`settings.system.encryptionHealth.okBadge`:`settings.system.encryptionHealth.warningBadge`)}):null,(0,N.jsx)(f,{variant:`secondary`,size:`sm`,loading:n,onClick:i,children:a(`settings.system.databaseRefreshButton`)})]})]}),t?(0,N.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,N.jsx)(c,{variant:`row`}),(0,N.jsx)(c,{variant:`row`}),(0,N.jsx)(c,{variant:`row`}),(0,N.jsx)(c,{variant:`row`})]}):r&&!e?(0,N.jsx)(p,{severity:`error`,code:r.code,message:r.message,action:{label:a(`settings.retry`),onClick:i}}):e?(0,N.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[r?(0,N.jsx)(p,{severity:`error`,code:r.code,message:r.message,action:{label:a(`settings.retry`),onClick:i}}):null,(0,N.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,N.jsx)(l,{label:a(`settings.system.encryptionHealth.tileActiveKey`),value:e.active_key_id||a(`settings.system.encryptionHealth.unconfigured`),tone:e.configured?`ok`:`warn`}),(0,N.jsx)(l,{label:a(`settings.system.encryptionHealth.tileStrictV2`),value:e.strict_v2?a(`settings.system.encryptionHealth.enabled`):a(`settings.system.encryptionHealth.disabled`),tone:e.strict_v2?`ok`:`warn`}),(0,N.jsx)(l,{label:a(`settings.system.encryptionHealth.tileKeyringCount`),value:String(e.keyring_key_count)}),(0,N.jsx)(l,{label:a(`settings.system.encryptionHealth.tileLegacyRows`),value:String(e.legacy_v1_rows),tone:e.legacy_v1_rows>0?`warn`:`ok`})]}),h.length>0?(0,N.jsx)(`div`,{className:`flex flex-wrap items-center gap-1.5`,children:h.map(([e,t])=>(0,N.jsxs)(ee,{size:`sm`,translate:`no`,className:`mono bg-warn-tint text-warn`,children:[e,`: `,t]},e))}):null,u.length>0?(0,N.jsx)(`div`,{className:`flex flex-col gap-2`,children:u.map(e=>(0,N.jsx)(p,{severity:`warning`,code:e,message:o(e)},e))}):null]}):null]})}var N;function P(){return(P=e((()=>{u(),h(),N=a()})))()}function F({data:e,loading:t,refreshing:n,error:r,onRefresh:i}){let{t:a}=m(),o=e=>{switch(e){case`forwarded_headers_untrusted`:return a(`settings.system.proxyCheck.warnings.forwarded_headers_untrusted`);case`trust_proxy_without_forwarded_headers`:return a(`settings.system.proxyCheck.warnings.trust_proxy_without_forwarded_headers`);case`insecure_transport`:return a(`settings.system.proxyCheck.warnings.insecure_transport`);case`secure_cookies_never`:return a(`settings.system.proxyCheck.warnings.secure_cookies_never`);case`secure_cookies_always_over_http`:return a(`settings.system.proxyCheck.warnings.secure_cookies_always_over_http`);default:return e}},s=e?.status===`ok`,u=e?.warnings??[];return(0,I.jsxs)(`section`,{"aria-labelledby":`system-proxy-check-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,I.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,I.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,I.jsx)(`h2`,{id:`system-proxy-check-heading`,className:`type-heading-display text-fg`,children:a(`settings.system.proxyCheck.heading`)}),(0,I.jsx)(`p`,{className:`type-body text-fg-secondary`,children:a(`settings.system.proxyCheck.description`)})]}),(0,I.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[e?(0,I.jsx)(d,{variant:s?`up`:`degraded`,label:a(s?`settings.system.proxyCheck.okBadge`:`settings.system.proxyCheck.warningBadge`)}):null,(0,I.jsx)(f,{variant:`secondary`,size:`sm`,loading:n,onClick:i,children:a(`settings.system.databaseRefreshButton`)})]})]}),t?(0,I.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,I.jsx)(c,{variant:`row`}),(0,I.jsx)(c,{variant:`row`}),(0,I.jsx)(c,{variant:`row`}),(0,I.jsx)(c,{variant:`row`})]}):r&&!e?(0,I.jsx)(p,{severity:`error`,code:r.code,message:r.message,action:{label:a(`settings.retry`),onClick:i}}):e?(0,I.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[r?(0,I.jsx)(p,{severity:`error`,code:r.code,message:r.message,action:{label:a(`settings.retry`),onClick:i}}):null,(0,I.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,I.jsx)(l,{label:a(`settings.system.proxyCheck.tileClientIp`),value:e.detected_client_ip,secondary:a(`settings.system.proxyCheck.remoteSecondary`,{addr:e.remote_addr})}),(0,I.jsx)(l,{label:a(`settings.system.proxyCheck.tileProxyTrust`),value:e.via_trusted_proxy?a(`settings.system.proxyCheck.viaTrustedProxy`):e.trust_proxy_client?a(`settings.system.proxyCheck.directTrustEnabled`):a(`settings.system.proxyCheck.directMode`),secondary:a(`settings.system.proxyCheck.trustedCountSecondary`,{count:e.trusted_proxies_count}),tone:u.includes(`forwarded_headers_untrusted`)?`warn`:void 0}),(0,I.jsx)(l,{label:a(`settings.system.proxyCheck.tileTransport`),value:e.effective_https?e.direct_tls?a(`settings.system.proxyCheck.directTls`):a(`settings.system.proxyCheck.proxiedHttps`):a(`settings.system.proxyCheck.plainHttp`),secondary:e.forwarded_proto?`X-Forwarded-Proto: ${e.forwarded_proto}`:a(`settings.system.proxyCheck.noForwardedProto`),tone:e.effective_https?`ok`:`warn`}),(0,I.jsx)(l,{label:a(`settings.system.proxyCheck.tileCookies`),value:e.secure_cookie_resolved?a(`settings.system.proxyCheck.cookieSecureOn`):a(`settings.system.proxyCheck.cookieSecureOff`),secondary:a(`settings.system.proxyCheck.cookiePolicySecondary`,{policy:e.secure_cookies_policy}),tone:e.secure_cookie_resolved?`ok`:`warn`})]}),u.length>0?(0,I.jsx)(`div`,{className:`flex flex-col gap-2`,children:u.map(e=>(0,I.jsx)(p,{severity:`warning`,code:e,message:o(e)},e))}):null]}):null]})}var I;function L(){return(L=e((()=>{u(),h(),I=a()})))()}function R(){let{t:e}=m(),t=A(),n=O();return(0,z.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,z.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,z.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,z.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,z.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,z.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,z.jsx)(`div`,{className:`flex shrink-0 items-center`,children:(0,z.jsx)(d,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status})}):null]}),t.isHealthLoading?(0,z.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`})]}):t.healthError?(0,z.jsx)(p,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,z.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,z.jsx)(l,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,z.jsx)(l,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,z.jsx)(l,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,z.jsx)(l,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,z.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,z.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,z.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,z.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,z.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,z.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,z.jsx)(d,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,z.jsx)(f,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,z.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`}),(0,z.jsx)(c,{variant:`row`})]}):t.databaseError&&!t.database?(0,z.jsx)(p,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,z.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,z.jsx)(p,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,z.jsx)(p,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,z.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,z.jsx)(l,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,z.jsx)(l,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,z.jsx)(l,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,z.jsx)(l,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,z.jsx)(`div`,{className:`mt-auto`,children:(0,z.jsx)(p,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]}),n.isOperator?(0,z.jsxs)(z.Fragment,{children:[(0,z.jsx)(F,{data:n.proxyCheck,loading:n.isProxyCheckLoading,refreshing:n.isProxyCheckRefreshing,error:n.proxyCheckError,onRefresh:n.refreshProxyCheck}),(0,z.jsx)(M,{data:n.encryptionHealth,loading:n.isEncryptionLoading,refreshing:n.isEncryptionRefreshing,error:n.encryptionError,onRefresh:n.refreshEncryptionHealth})]}):null]})}var z;function B(){return(B=e((()=>{u(),h(),k(),j(),P(),L(),z=a()})))()}var V,H,U,W,G,K,q,J,Y,X,Z,Q;function $(){return($=e((()=>{n(),ae(),ie(),re(),i(),S(),se(),_(),B(),V=a(),t(),{expect:H}=__STORYBOOK_MODULE_TEST__,U=r.meta({title:`Settings/SystemTab`,component:R,parameters:{useMsw:!0},decorators:[e=>(0,V.jsx)(g,{skipInitialBoot:!0,initialAdmin:{id:1,username:`admin-ops`,role:`owner`,totp_enabled:!0},children:(0,V.jsx)(e,{})})],beforeEach({msw:e}){e.use(y.get(`/api/v1/system/database`,()=>v.json(x)),...b)}}),W=U.story({play:async({canvas:e})=>{await H(await e.findByText(`PostgreSQL`)).toBeVisible(),await H(e.getByText(`17.4`)).toBeVisible(),await H(e.getByText(`v1`)).toBeVisible(),await H(e.getByText(`2 / 25`)).toBeVisible(),await H(e.getByText(/pg_dump/i)).toBeVisible()}}),G=U.story({beforeEach({msw:e}){e.use(y.get(`/api/v1/system/database`,()=>v.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...b)},play:async({canvas:e})=>{await H(await e.findByText(`Degraded`)).toBeVisible(),await H(e.getByText(/reported a degraded state/i)).toBeVisible(),await H(e.getByText(`0 / 25`)).toBeVisible()}}),K=U.story({beforeEach({msw:e}){e.use(y.get(`/api/v1/system/database`,()=>v.json({code:`internal_error`,error:`database status check failed`},{status:500})),...b)},play:async({canvas:e})=>{await H(await e.findByText(/database status check failed/i)).toBeVisible(),await H(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),q=U.story({globals:{locale:`ru`},play:async({canvas:e})=>{await H(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await H(await e.findByText(`17.4`)).toBeVisible(),await H(e.getByText(`v1`)).toBeVisible()}}),J=U.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(y.get(`/api/v1/system/database`,async()=>(await oe(`infinite`),v.json(x))),...b)},play:async({canvas:e})=>{await H(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await H(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),Y=U.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await H(await e.findByText(`PostgreSQL`)).toBeVisible(),await H(e.getByText(`2 / 25`)).toBeVisible()}}),X=U.story({beforeEach({msw:e}){e.use(y.get(`/api/v1/system/database`,()=>v.json(x)),y.get(`/api/v1/system/proxy-check`,()=>v.json({status:`warning`,detected_client_ip:`198.51.100.42`,remote_addr:`198.51.100.42`,trust_proxy_client:!1,via_trusted_proxy:!1,trusted_proxies_count:2,direct_tls:!1,forwarded_proto:`https`,forwarded_for_present:!0,effective_https:!1,secure_cookies_policy:`never`,secure_cookie_resolved:!1,warnings:[`forwarded_headers_untrusted`,`insecure_transport`,`secure_cookies_never`]})),y.get(`/api/v1/system/encryption-health`,()=>v.json({status:`warning`,configured:!0,active_key_id:`k2-9f4c1a0b`,strict_v2:!1,keyring_key_count:2,legacy_v1_rows:3,legacy_v1_by_column:{"nodes.reality_private_key_enc":2,"providers.config_enc":1},warnings:[`legacy_v1_present`,`strict_v2_disabled`,`multiple_keyring_keys`]})),...b)},play:async({canvas:e})=>{await H(await e.findByRole(`heading`,{name:`Proxy & TLS Self-Check`})).toBeVisible(),await H(await e.findByRole(`heading`,{name:`Encryption Health`})).toBeVisible(),await H(await e.findByText(/nodes\.reality_private_key_enc: 2/i)).toBeVisible(),await H(e.getByText(/legacy v1 encrypted rows remain/i)).toBeVisible()}}),Z=U.story({decorators:[e=>(0,V.jsx)(g,{skipInitialBoot:!0,initialAdmin:{id:3,username:`audit-viewer`,role:`viewer`,totp_enabled:!1},children:(0,V.jsx)(e,{})})],play:async({canvas:e})=>{await H(await e.findByText(`PostgreSQL`)).toBeVisible(),await H(e.queryByRole(`heading`,{name:`Proxy & TLS Self-Check`})).toBeNull(),await H(e.queryByRole(`heading`,{name:`Encryption Health`})).toBeNull()}}),Q=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`,`DiagnosticsWarnings`,`ViewerHidesDiagnostics`],W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
    await expect(canvas.getByText(/pg_dump/i)).toBeVisible();
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({
          engine: 'postgresql',
          status: 'degraded',
          server_version: '',
          schema_version: 0,
          pool: {
            acquired_conns: 0,
            idle_conns: 0,
            total_conns: 0,
            max_conns: 25,
          },
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Degraded')).toBeVisible();
    await expect(canvas.getByText(/reported a degraded state/i)).toBeVisible();
    await expect(canvas.getByText('0 / 25')).toBeVisible();
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({ code: 'internal_error', error: 'database status check failed' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(/database status check failed/i)).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Retry' })).toBeVisible();
  },
})`,...K.input.parameters?.docs?.source}}},q.input.parameters={...q.input.parameters,docs:{...q.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: /База данных PostgreSQL/i })).toBeVisible();
    await expect(await canvas.findByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
  },
})`,...q.input.parameters?.docs?.source}}},J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', async () => {
        await delay('infinite');
        return HttpResponse.json(MOCK_SYSTEM_DATABASE);
      }),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'PostgreSQL Database' })).toBeVisible();
    await expect(canvas.queryByText('17.4')).not.toBeInTheDocument();
  },
})`,...J.input.parameters?.docs?.source}}},Y.input.parameters={...Y.input.parameters,docs:{...Y.input.parameters?.docs,source:{originalSource:`meta.story({
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
  },
})`,...Y.input.parameters?.docs?.source}}},X.input.parameters={...X.input.parameters,docs:{...X.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () => HttpResponse.json(MOCK_SYSTEM_DATABASE)),
      http.get('/api/v1/system/proxy-check', () =>
        HttpResponse.json({
          status: 'warning',
          detected_client_ip: '198.51.100.42',
          remote_addr: '198.51.100.42',
          trust_proxy_client: false,
          via_trusted_proxy: false,
          trusted_proxies_count: 2,
          direct_tls: false,
          forwarded_proto: 'https',
          forwarded_for_present: true,
          effective_https: false,
          secure_cookies_policy: 'never',
          secure_cookie_resolved: false,
          warnings: ['forwarded_headers_untrusted', 'insecure_transport', 'secure_cookies_never'],
        }),
      ),
      http.get('/api/v1/system/encryption-health', () =>
        HttpResponse.json({
          status: 'warning',
          configured: true,
          active_key_id: 'k2-9f4c1a0b',
          strict_v2: false,
          keyring_key_count: 2,
          legacy_v1_rows: 3,
          legacy_v1_by_column: { 'nodes.reality_private_key_enc': 2, 'providers.config_enc': 1 },
          warnings: ['legacy_v1_present', 'strict_v2_disabled', 'multiple_keyring_keys'],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Proxy & TLS Self-Check' })).toBeVisible();
    await expect(await canvas.findByRole('heading', { name: 'Encryption Health' })).toBeVisible();
    await expect(await canvas.findByText(/nodes\\.reality_private_key_enc: 2/i)).toBeVisible();
    await expect(canvas.getByText(/legacy v1 encrypted rows remain/i)).toBeVisible();
  },
})`,...X.input.parameters?.docs?.source}}},Z.input.parameters={...Z.input.parameters,docs:{...Z.input.parameters?.docs,source:{originalSource:`meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 3, username: 'audit-viewer', role: 'viewer', totp_enabled: false }}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.queryByRole('heading', { name: 'Proxy & TLS Self-Check' })).toBeNull();
    await expect(canvas.queryByRole('heading', { name: 'Encryption Health' })).toBeNull();
  },
})`,...Z.input.parameters?.docs?.source}}}})))()}$();export{G as Degraded,X as DiagnosticsWarnings,W as Healthy,J as Loading,Y as MobileViewport,K as RequestError,q as RussianLocale,Z as ViewerHidesDiagnostics,Q as __namedExportsOrder};