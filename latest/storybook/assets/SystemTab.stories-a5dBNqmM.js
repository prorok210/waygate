import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-ClUdAu7I.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,t as c}from"./useQuery-D_sfJg_j.js";import{i as l,t as u}from"./queryKeys-CLn80M88.js";import{$t as d,Dr as f,Gt as p,_t as m,d as h,f as g,in as _,qt as v,t as y,z as b}from"./i18n-BIA5nPjh.js";import{t as x}from"./useSyncedSearchParams-BZbNnmKM.js";import{n as S,t as C}from"./http-response-BkOidJ8Q.js";import{n as w,t as T}from"./http-T9733LiY.js";import{n as E,t as ee}from"./delay-By76GLbV.js";import{r as D,t as O}from"./handlers-CHlTWi2k.js";import{a as k,c as te}from"./fixtures-ukhovYUR.js";import{a as A,c as j,d as M,l as ne,o as re,r as N}from"./client-BOw2XsHH.js";import{i as ie,t as ae}from"./settings.queries-bHr5Cnx_.js";var P,oe,F,I,se;function L(){return(L=e((()=>{j(),P=u(`auth`),oe=u(`health`),F={health:()=>oe.all,me:()=>P.of(`me`),sessions:()=>P.of(`sessions`)},I={health:e=>N.get(`/api/v1/health`,e),me:e=>N.get(`/api/v1/auth/me`,e),login:e=>N.post(`/api/v1/auth/login`,e),verifyTotp:e=>N.post(`/api/v1/auth/totp`,e),logout:()=>N.post(`/api/v1/auth/logout`),setupTotp:()=>N.post(`/api/v1/auth/totp/setup`),enableTotp:e=>N.post(`/api/v1/auth/totp/enable`,e),disableTotp:e=>N.post(`/api/v1/auth/totp/disable`,e),changePassword:e=>N.post(`/api/v1/auth/change-password`,e),listSessions:e=>N.get(`/api/v1/auth/sessions`,e),revokeSession:e=>N.delete(`/api/v1/auth/sessions/${encodeURIComponent(e)}`),revokeOtherSessions:()=>N.post(`/api/v1/auth/sessions/revoke-others`)},se={health:()=>l({queryKey:F.health(),queryFn:({signal:e})=>I.health({signal:e})}),me:()=>l({queryKey:F.me(),queryFn:({signal:e})=>I.me({signal:e})}),sessions:()=>l({queryKey:F.sessions(),queryFn:({signal:e})=>I.listSessions({signal:e})})}})))()}function ce(){return(ce=e((()=>{L()})))()}function le(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function R(){if(typeof window>`u`)return null;if(f()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return le(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return le(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function ue({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,z.useState)(i),[s,c]=(0,z.useState)(null),[l,u]=(0,z.useState)(null),[d,f]=(0,z.useState)(null),[p,m]=(0,z.useState)(null),[h,g]=(0,z.useState)(null),[_,v]=(0,z.useState)(null),[y,b]=(0,z.useState)(!1),x=(0,z.useRef)(i),S=(0,z.useRef)(!1),C=(0,z.useCallback)(e=>{ne(e),u(e)},[]),w=(0,z.useCallback)((e,t)=>{ne(t),u(t),c(e),f(null),g(null),S.current=!1,b(!1),x.current=`authenticated`,o(`authenticated`)},[]),T=(0,z.useCallback)(e=>{f(e),S.current=!1,b(!1);let t=e?`totp_required`:`unauthenticated`;x.current=t,o(t)},[]),E=(0,z.useCallback)(e=>{if(A(),u(null),c(null),f(null),e?.preserveReturnUrl){if(!(x.current===`unauthenticated`&&S.current)){S.current=!1,b(!1);let e=R();e&&v(e)}}else S.current=!0,b(!0),v(null);x.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r]),ee=(0,z.useCallback)(()=>{v(null)},[]),D=(0,z.useCallback)(()=>{S.current=!1,b(!1)},[]),O=(0,z.useCallback)(async()=>{try{let e=await I.health();m(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;g(t),x.current=`unreachable`,o(`unreachable`);return}try{let e=await I.me();C(e.csrf_token),c(e.admin),f(null),S.current=!1,b(!1),x.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof M&&e.status===401){A(),u(null),c(null),S.current=!1,b(!1);let e=R();e&&v(e),x.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;g(t),x.current=`unreachable`,o(`unreachable`)}},[C]),k=(0,z.useCallback)(async()=>{x.current=`booting`,o(`booting`),g(null),await O()},[O]);(0,z.useEffect)(()=>{re({onUnauthorized:()=>{E({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)}})},[E,n]),(0,z.useEffect)(()=>{if(t)return;let e=!0;return I.health().then(t=>{if(e)return m(t),I.me()}).then(t=>{e&&t&&(C(t.csrf_token),c(t.admin),f(null),S.current=!1,b(!1),x.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof M&&t.status===401){A(),u(null),c(null),S.current=!1,b(!1);let e=R();e&&v(e),x.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;g(n),x.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,C]);let te=(0,z.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:d,health:p,bootError:h,returnUrl:_,suppressReturnUrlRedirect:y,retryBoot:k,setSession:w,setTotpChallenge:T,clearSession:E,clearReturnUrl:ee,clearReturnUrlSuppression:D,syncCsrf:C}),[a,s,l,d,p,h,_,y,k,w,T,E,ee,D,C]);return(0,fe.jsx)(B.Provider,{value:te,children:e})}function de(){let e=(0,z.useContext)(B);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var z,fe,B;function V(){return(V=e((()=>{z=a(),j(),L(),fe=o(),B=(0,z.createContext)(null)})))()}function H(){return(H=e((()=>{a(),j(),x(),y(),L(),V()})))()}function pe(){return(pe=e((()=>{a(),j(),x(),g(),y(),L(),V()})))()}function me(){return(me=e((()=>{a(),_(),g(),y(),V(),o()})))()}function he(){return(he=e((()=>{g(),y(),H(),o()})))()}function ge(){return(ge=e((()=>{g(),y(),o()})))()}function U(){return(U=e((()=>{ce(),L(),V(),H(),pe(),me(),he(),ge()})))()}function _e(){let{health:e}=de(),{t}=h(),n=s({...se.health(),initialData:e??void 0}),r=s({...ie.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof M?n.error.code:void 0,message:n.error instanceof M?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,c=r.error?{code:r.error instanceof M?r.error.code:void 0,message:r.error instanceof M?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:c,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function ve(){return(ve=e((()=>{c(),j(),y(),U(),ae()})))()}function ye(){let{t:e}=h(),t=_e();return(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,W.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,W.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,W.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,W.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,W.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,W.jsx)(b,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`})]}):t.healthError?(0,W.jsx)(v,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(m,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,W.jsx)(m,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,W.jsx)(m,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,W.jsx)(m,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,W.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,W.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,W.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,W.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,W.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,W.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,W.jsx)(b,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,W.jsx)(d,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`}),(0,W.jsx)(p,{variant:`row`})]}):t.databaseError&&!t.database?(0,W.jsx)(v,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,W.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,W.jsx)(v,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,W.jsx)(v,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(m,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,W.jsx)(m,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,W.jsx)(m,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,W.jsx)(m,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,W.jsx)(`div`,{className:`mt-auto`,children:(0,W.jsx)(v,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var W;function be(){return(be=e((()=>{g(),y(),ve(),W=o()})))()}var G,K,q,J,Y,X,Z,Q,$,xe;function Se(){return(Se=e((()=>{n(),E(),w(),S(),i(),te(),D(),U(),be(),G=o(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=r.meta({title:`Settings/SystemTab`,component:ye,parameters:{useMsw:!0},decorators:[e=>(0,G.jsx)(ue,{skipInitialBoot:!0,children:(0,G.jsx)(e,{})})],beforeEach({msw:e}){e.use(T.get(`/api/v1/system/database`,()=>C.json(k)),...O)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(T.get(`/api/v1/system/database`,()=>C.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...O)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(T.get(`/api/v1/system/database`,()=>C.json({code:`internal_error`,error:`database status check failed`},{status:500})),...O)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(T.get(`/api/v1/system/database`,async()=>(await ee(`infinite`),C.json(k))),...O)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),xe=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...$.input.parameters?.docs?.source}}}})))()}Se();export{Y as Degraded,J as Healthy,Q as Loading,$ as MobileViewport,X as RequestError,Z as RussianLocale,xe as __namedExportsOrder};