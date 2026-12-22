const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["./StepUpDialog-CmsU3vG7.js","./rolldown-runtime-Dxh6kD9_.js","./react-Dl6wxFMh.js","./jsx-runtime-DclU3Yl9.js","./queryKeys-Ck_oXxDi.js","./i18n-BnK-XAZx.js","./preload-helper-DT1md7C8.js","./react-dom-BvqlQQhm.js","./auth.queries-U_tDVN4V.js"])))=>i.map(i=>d[i]);
import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preload-helper-DT1md7C8.js";import{n as a,t as o}from"./preview-BkNuQHf7.js";import{t as s}from"./react-Dl6wxFMh.js";import{t as c}from"./jsx-runtime-DclU3Yl9.js";import{i as l,r as u}from"./useMutation-0K_O52NP.js";import{$t as ee,K as d,Zt as f,a as te,pt as p,t as m,v as h,y as g}from"./ui-DH7H_Eq8.js";import{C as _,O as v,T as ne,b as y,x as re}from"./queryKeys-Ck_oXxDi.js";import{Fi as b,H as x,M as S,Ni as C,O as w,Ri as T,T as E,V as D,is as ie,p as O,t as k}from"./i18n-BnK-XAZx.js";import{t as A}from"./useSyncedSearchParams-BUvSVZKi.js";import{n as j,t as M}from"./http-response-BkOidJ8Q.js";import{n as N,t as P}from"./http-T9733LiY.js";import{n as F,t as ae}from"./delay-By76GLbV.js";import{r as oe,t as I}from"./handlers-BxeruUrl.js";import{a as se,c as ce}from"./fixtures-D6Ap_CZX.js";import{n as le,r as L,t as R}from"./auth.queries-U_tDVN4V.js";import{r as ue,t as de}from"./settings.queries-DeytaNaP.js";function fe(){return(fe=e((()=>{L()})))()}function pe(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function z(){if(typeof window>`u`)return null;if(ee()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return pe(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return pe(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function me({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,B.useState)(i),[s,c]=(0,B.useState)(null),[l,u]=(0,B.useState)(null),[ee,d]=(0,B.useState)(null),[f,te]=(0,B.useState)(null),[p,m]=(0,B.useState)(null),[h,g]=(0,B.useState)(null),[_,b]=(0,B.useState)(!1),[x,S]=(0,B.useState)(!1),C=(0,B.useRef)(i),w=(0,B.useRef)(!1),T=(0,B.useRef)(null),E=(0,B.useRef)(null),D=(0,B.useCallback)(e=>{let t=E.current;E.current=null,T.current=null,S(!1),t?.(e)},[]),ie=(0,B.useCallback)(()=>{if(T.current)return T.current;let e=new Promise(e=>{E.current=e});return T.current=e,S(!0),e},[]),O=(0,B.useCallback)(e=>{ne(e),u(e)},[]),k=(0,B.useCallback)((e,t)=>{ne(t),u(t),c(e),d(null),m(null),w.current=!1,b(!1),C.current=`authenticated`,o(`authenticated`)},[]),A=(0,B.useCallback)(e=>{d(e),w.current=!1,b(!1);let t=e?`totp_required`:`unauthenticated`;C.current=t,o(t)},[]),j=(0,B.useCallback)(e=>{if(D(!1),y(),u(null),c(null),d(null),e?.preserveReturnUrl){if(!(C.current===`unauthenticated`&&w.current)){w.current=!1,b(!1);let e=z();e&&g(e)}}else w.current=!0,b(!0),g(null);C.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r,D]),M=(0,B.useCallback)(()=>{g(null)},[]),N=(0,B.useCallback)(()=>{w.current=!1,b(!1)},[]),P=(0,B.useCallback)(async()=>{try{let e=await R.health();te(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),C.current=`unreachable`,o(`unreachable`);return}try{let e=await R.me();O(e.csrf_token),c(e.admin),d(null),w.current=!1,b(!1),C.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof v&&e.status===401){y(),u(null),c(null),w.current=!1,b(!1);let e=z();e&&g(e),C.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),C.current=`unreachable`,o(`unreachable`)}},[O]),F=(0,B.useCallback)(async()=>{C.current=`booting`,o(`booting`),m(null),await P()},[P]);(0,B.useEffect)(()=>{re({onUnauthorized:()=>{j({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)},onStepUpRequired:()=>ie()})},[j,n,ie]),(0,B.useEffect)(()=>{if(t)return;let e=!0;return R.health().then(t=>{if(e)return te(t),R.me()}).then(t=>{e&&t&&(O(t.csrf_token),c(t.admin),d(null),w.current=!1,b(!1),C.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof v&&t.status===401){y(),u(null),c(null),w.current=!1,b(!1);let e=z();e&&g(e),C.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;m(n),C.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,O]);let ae=(0,B.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:ee,health:f,bootError:p,returnUrl:h,suppressReturnUrlRedirect:_,retryBoot:F,setSession:k,setTotpChallenge:A,clearSession:j,clearReturnUrl:M,clearReturnUrlSuppression:N,syncCsrf:O}),[a,s,l,ee,f,p,h,_,F,k,A,j,M,N,O]);return(0,V.jsxs)(H.Provider,{value:ae,children:[e,x?(0,V.jsx)(B.Suspense,{fallback:null,children:(0,V.jsx)(ge,{open:x,requiresTotp:!!s?.totp_enabled,username:s?.username,onSuccess:()=>D(!0),onCancel:()=>D(!1)})}):null]})}function he(){let e=(0,B.useContext)(H);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var B,V,ge,H;function U(){return(U=e((()=>{B=s(),_(),L(),V=c(),r(),ge=(0,B.lazy)(()=>i(()=>import(`./StepUpDialog-CmsU3vG7.js`).then(e=>(e.r(),e.n)).then(e=>({default:e.StepUpDialog})),__vite__mapDeps([0,1,2,3,4,5,6,7,8]),import.meta.url)),H=(0,B.createContext)(null)})))()}function W(){return(W=e((()=>{s(),_(),A(),k(),L(),U()})))()}function _e(){return(_e=e((()=>{s(),_(),A(),te(),k(),L(),U()})))()}function ve(){return(ve=e((()=>{s(),T(),b(),w(),g(),ie(),f(),k(),U(),c()})))()}function ye(){return(ye=e((()=>{b(),S(),x(),E(),f(),k(),W(),c()})))()}function be(){return(be=e((()=>{b(),S(),x(),w(),f(),k(),c()})))()}function xe(){return(xe=e((()=>{fe(),L(),U(),W(),_e(),ve(),ye(),be()})))()}function Se(){let{health:e}=he(),{t}=O(),n=l({...le.health(),initialData:e??void 0}),r=l({...ue.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof v?n.error.code:void 0,message:n.error instanceof v?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,s=r.error?{code:r.error instanceof v?r.error.code:void 0,message:r.error instanceof v?r.error.error:t(`settings.system.databaseLoadError`)}:null,c=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:s,poolUsagePercent:c,refreshDatabase:()=>void r.refetch()}}function Ce(){return(Ce=e((()=>{u(),_(),k(),xe(),de()})))()}function we(){let{t:e}=O(),t=Se();return(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,G.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,G.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,G.jsx)(h,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.healthError?(0,G.jsx)(D,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,G.jsx)(d,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,G.jsx)(d,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,G.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,G.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,G.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,G.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,G.jsx)(h,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,G.jsx)(C,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.databaseError&&!t.database?(0,G.jsx)(D,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,G.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,G.jsx)(D,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,G.jsx)(D,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,G.jsx)(d,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,G.jsx)(d,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,G.jsx)(`div`,{className:`mt-auto`,children:(0,G.jsx)(D,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var G;function Te(){return(Te=e((()=>{m(),k(),Ce(),G=c()})))()}var Ee,K,q,J,Y,X,Z,Q,$,De;function Oe(){return(Oe=e((()=>{n(),F(),N(),j(),o(),ce(),oe(),xe(),Te(),Ee=c(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=a.meta({title:`Settings/SystemTab`,component:we,parameters:{useMsw:!0},decorators:[e=>(0,Ee.jsx)(me,{skipInitialBoot:!0,children:(0,Ee.jsx)(e,{})})],beforeEach({msw:e}){e.use(P.get(`/api/v1/system/database`,()=>M.json(se)),...I)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(P.get(`/api/v1/system/database`,()=>M.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...I)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(P.get(`/api/v1/system/database`,()=>M.json({code:`internal_error`,error:`database status check failed`},{status:500})),...I)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(P.get(`/api/v1/system/database`,async()=>(await ae(`infinite`),M.json(se))),...I)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),De=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...$.input.parameters?.docs?.source}}}})))()}Oe();export{Y as Degraded,J as Healthy,Q as Loading,$ as MobileViewport,X as RequestError,Z as RussianLocale,De as __namedExportsOrder};