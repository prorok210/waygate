import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BPhwHI6z.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,t as c}from"./useQuery-D_sfJg_j.js";import{i as l,t as u}from"./queryKeys-CLn80M88.js";import{$t as d,Cr as f,Dr as ee,N as p,P as te,Tt as m,Ut as h,Vt as g,Wt as _,Zt as v,b as y,g as b,it as x,mt as S,nn as C,p as w,pt as T,qn as E,t as D}from"./i18n-kFbpQZF5.js";import{t as O}from"./useSyncedSearchParams-CTy84eLU.js";import{n as ne,t as k}from"./http-response-BkOidJ8Q.js";import{n as re,t as A}from"./http-T9733LiY.js";import{n as ie,t as ae}from"./delay-By76GLbV.js";import{r as oe,t as j}from"./handlers-MQewpAaY.js";import{a as se,c as ce}from"./fixtures-CIl3XDD7.js";import{a as M,c as N,d as P,l as le,o as ue,r as F}from"./client-BOw2XsHH.js";import{i as de,t as fe}from"./settings.queries-bHr5Cnx_.js";var I,pe,L,R,me;function z(){return(z=e((()=>{N(),I=u(`auth`),pe=u(`health`),L={health:()=>pe.all,me:()=>I.of(`me`),sessions:()=>I.of(`sessions`)},R={health:e=>F.get(`/api/v1/health`,e),me:e=>F.get(`/api/v1/auth/me`,e),login:e=>F.post(`/api/v1/auth/login`,e),verifyTotp:e=>F.post(`/api/v1/auth/totp`,e),logout:()=>F.post(`/api/v1/auth/logout`),setupTotp:()=>F.post(`/api/v1/auth/totp/setup`),enableTotp:e=>F.post(`/api/v1/auth/totp/enable`,e),disableTotp:e=>F.post(`/api/v1/auth/totp/disable`,e),changePassword:e=>F.post(`/api/v1/auth/change-password`,e),listSessions:e=>F.get(`/api/v1/auth/sessions`,e),revokeSession:e=>F.delete(`/api/v1/auth/sessions/${encodeURIComponent(e)}`),revokeOtherSessions:()=>F.post(`/api/v1/auth/sessions/revoke-others`)},me={health:()=>l({queryKey:L.health(),queryFn:({signal:e})=>R.health({signal:e})}),me:()=>l({queryKey:L.me(),queryFn:({signal:e})=>R.me({signal:e})}),sessions:()=>l({queryKey:L.sessions(),queryFn:({signal:e})=>R.listSessions({signal:e})})}})))()}function he(){return(he=e((()=>{z()})))()}function ge(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function B(){if(typeof window>`u`)return null;if(ee()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return ge(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return ge(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function _e({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,V.useState)(i),[s,c]=(0,V.useState)(null),[l,u]=(0,V.useState)(null),[d,f]=(0,V.useState)(null),[ee,p]=(0,V.useState)(null),[te,m]=(0,V.useState)(null),[h,g]=(0,V.useState)(null),[_,v]=(0,V.useState)(!1),y=(0,V.useRef)(i),b=(0,V.useRef)(!1),x=(0,V.useCallback)(e=>{le(e),u(e)},[]),S=(0,V.useCallback)((e,t)=>{le(t),u(t),c(e),f(null),m(null),b.current=!1,v(!1),y.current=`authenticated`,o(`authenticated`)},[]),C=(0,V.useCallback)(e=>{f(e),b.current=!1,v(!1);let t=e?`totp_required`:`unauthenticated`;y.current=t,o(t)},[]),w=(0,V.useCallback)(e=>{if(M(),u(null),c(null),f(null),e?.preserveReturnUrl){if(!(y.current===`unauthenticated`&&b.current)){b.current=!1,v(!1);let e=B();e&&g(e)}}else b.current=!0,v(!0),g(null);y.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r]),T=(0,V.useCallback)(()=>{g(null)},[]),E=(0,V.useCallback)(()=>{b.current=!1,v(!1)},[]),D=(0,V.useCallback)(async()=>{try{let e=await R.health();p(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),y.current=`unreachable`,o(`unreachable`);return}try{let e=await R.me();x(e.csrf_token),c(e.admin),f(null),b.current=!1,v(!1),y.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof P&&e.status===401){M(),u(null),c(null),b.current=!1,v(!1);let e=B();e&&g(e),y.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),y.current=`unreachable`,o(`unreachable`)}},[x]),O=(0,V.useCallback)(async()=>{y.current=`booting`,o(`booting`),m(null),await D()},[D]);(0,V.useEffect)(()=>{ue({onUnauthorized:()=>{w({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)}})},[w,n]),(0,V.useEffect)(()=>{if(t)return;let e=!0;return R.health().then(t=>{if(e)return p(t),R.me()}).then(t=>{e&&t&&(x(t.csrf_token),c(t.admin),f(null),b.current=!1,v(!1),y.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof P&&t.status===401){M(),u(null),c(null),b.current=!1,v(!1);let e=B();e&&g(e),y.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;m(n),y.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,x]);let ne=(0,V.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:d,health:ee,bootError:te,returnUrl:h,suppressReturnUrlRedirect:_,retryBoot:O,setSession:S,setTotpChallenge:C,clearSession:w,clearReturnUrl:T,clearReturnUrlSuppression:E,syncCsrf:x}),[a,s,l,d,ee,te,h,_,O,S,C,w,T,E,x]);return(0,ye.jsx)(H.Provider,{value:ne,children:e})}function ve(){let e=(0,V.useContext)(H);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var V,ye,H;function U(){return(U=e((()=>{V=a(),N(),z(),ye=o(),H=(0,V.createContext)(null)})))()}function W(){return(W=e((()=>{a(),N(),O(),D(),z(),U()})))()}function be(){return(be=e((()=>{a(),N(),O(),y(),D(),z(),U()})))()}function xe(){return(xe=e((()=>{a(),C(),d(),T(),te(),E(),f(),D(),U(),o()})))()}function Se(){return(Se=e((()=>{d(),m(),_(),x(),f(),D(),W(),o()})))()}function Ce(){return(Ce=e((()=>{d(),m(),_(),T(),f(),D(),o()})))()}function we(){return(we=e((()=>{he(),z(),U(),W(),be(),xe(),Se(),Ce()})))()}function Te(){let{health:e}=ve(),{t}=w(),n=s({...me.health(),initialData:e??void 0}),r=s({...de.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof P?n.error.code:void 0,message:n.error instanceof P?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,c=r.error?{code:r.error instanceof P?r.error.code:void 0,message:r.error instanceof P?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:c,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function Ee(){return(Ee=e((()=>{c(),N(),D(),we(),fe()})))()}function De(){let{t:e}=w(),t=Te();return(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,G.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,G.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,G.jsx)(p,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`})]}):t.healthError?(0,G.jsx)(h,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(S,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,G.jsx)(S,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,G.jsx)(S,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,G.jsx)(S,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,G.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,G.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,G.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,G.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,G.jsx)(p,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,G.jsx)(v,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`}),(0,G.jsx)(g,{variant:`row`})]}):t.databaseError&&!t.database?(0,G.jsx)(h,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,G.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,G.jsx)(h,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,G.jsx)(h,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(S,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,G.jsx)(S,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,G.jsx)(S,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,G.jsx)(S,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,G.jsx)(`div`,{className:`mt-auto`,children:(0,G.jsx)(h,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var G;function Oe(){return(Oe=e((()=>{b(),D(),Ee(),G=o()})))()}var ke,K,q,J,Y,X,Z,Q,$,Ae;function je(){return(je=e((()=>{n(),ie(),re(),ne(),i(),ce(),oe(),we(),Oe(),ke=o(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=r.meta({title:`Settings/SystemTab`,component:De,parameters:{useMsw:!0},decorators:[e=>(0,ke.jsx)(_e,{skipInitialBoot:!0,children:(0,ke.jsx)(e,{})})],beforeEach({msw:e}){e.use(A.get(`/api/v1/system/database`,()=>k.json(se)),...j)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(A.get(`/api/v1/system/database`,()=>k.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...j)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(A.get(`/api/v1/system/database`,()=>k.json({code:`internal_error`,error:`database status check failed`},{status:500})),...j)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(A.get(`/api/v1/system/database`,async()=>(await ae(`infinite`),k.json(se))),...j)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),Ae=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
    await expect(canvas.getByText(/pg_dump/i)).toBeVisible();
  },
})`,...J.input.parameters?.docs?.source}}},Y.input.parameters={...Y.input.parameters,docs:{...Y.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...Y.input.parameters?.docs?.source}}},X.input.parameters={...X.input.parameters,docs:{...X.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...X.input.parameters?.docs?.source}}},Z.input.parameters={...Z.input.parameters,docs:{...Z.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: /База данных PostgreSQL/i })).toBeVisible();
    await expect(await canvas.findByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
  },
})`,...Z.input.parameters?.docs?.source}}},Q.input.parameters={...Q.input.parameters,docs:{...Q.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...Q.input.parameters?.docs?.source}}},$.input.parameters={...$.input.parameters,docs:{...$.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...$.input.parameters?.docs?.source}}}})))()}je();export{Y as Degraded,J as Healthy,Q as Loading,$ as MobileViewport,X as RequestError,Z as RussianLocale,Ae as __namedExportsOrder};