const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["./StepUpDialog-BIgroAgY.js","./rolldown-runtime-Dxh6kD9_.js","./react-Dl6wxFMh.js","./jsx-runtime-DclU3Yl9.js","./i18n-BNPF6asd.js","./preload-helper-DT1md7C8.js","./react-dom-BvqlQQhm.js","./keyboard-Cwd8I1-S.js","./client-BlonVUwP.js","./auth.queries-Ber5E_L8.js","./queryKeys-CLn80M88.js"])))=>i.map(i=>d[i]);
import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preload-helper-DT1md7C8.js";import{n as a,t as o}from"./preview-C82lhm2h.js";import{t as s}from"./react-Dl6wxFMh.js";import{t as c}from"./jsx-runtime-DclU3Yl9.js";import{n as l,t as u}from"./useQuery-D_sfJg_j.js";import{K as d,a as f,pt as p,rn as ee,t as te,tn as m,v as h,y as g}from"./ui-BJ03xBOQ.js";import{t as _}from"./useSyncedSearchParams-CiV452da.js";import{n as v,t as y}from"./http-response-BkOidJ8Q.js";import{n as ne,t as b}from"./http-T9733LiY.js";import{n as x,t as S}from"./delay-By76GLbV.js";import{D as C,I as w,L as T,St as E,Tt as D,bt as O,j as k,p as A,pa as re,t as j,w as M}from"./i18n-BNPF6asd.js";import{r as ie,t as N}from"./handlers-B00IAite.js";import{a as ae,c as oe}from"./fixtures-CIl3XDD7.js";import{a as P,c as F,d as I,l as se,o as ce}from"./client-BlonVUwP.js";import{n as le,r as L,t as R}from"./auth.queries-Ber5E_L8.js";import{i as ue,t as de}from"./settings.queries-D-Ll9Xjj.js";function fe(){return(fe=e((()=>{L()})))()}function pe(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function z(){if(typeof window>`u`)return null;if(ee()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return pe(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return pe(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function me({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,B.useState)(i),[s,c]=(0,B.useState)(null),[l,u]=(0,B.useState)(null),[d,f]=(0,B.useState)(null),[p,ee]=(0,B.useState)(null),[te,m]=(0,B.useState)(null),[h,g]=(0,B.useState)(null),[_,v]=(0,B.useState)(!1),[y,ne]=(0,B.useState)(!1),b=(0,B.useRef)(i),x=(0,B.useRef)(!1),S=(0,B.useRef)(null),C=(0,B.useRef)(null),w=(0,B.useCallback)(e=>{let t=C.current;C.current=null,S.current=null,ne(!1),t?.(e)},[]),T=(0,B.useCallback)(()=>{if(S.current)return S.current;let e=new Promise(e=>{C.current=e});return S.current=e,ne(!0),e},[]),E=(0,B.useCallback)(e=>{se(e),u(e)},[]),D=(0,B.useCallback)((e,t)=>{se(t),u(t),c(e),f(null),m(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`)},[]),O=(0,B.useCallback)(e=>{f(e),x.current=!1,v(!1);let t=e?`totp_required`:`unauthenticated`;b.current=t,o(t)},[]),k=(0,B.useCallback)(e=>{if(w(!1),P(),u(null),c(null),f(null),e?.preserveReturnUrl){if(!(b.current===`unauthenticated`&&x.current)){x.current=!1,v(!1);let e=z();e&&g(e)}}else x.current=!0,v(!0),g(null);b.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r,w]),A=(0,B.useCallback)(()=>{g(null)},[]),re=(0,B.useCallback)(()=>{x.current=!1,v(!1)},[]),j=(0,B.useCallback)(async()=>{try{let e=await R.health();ee(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),b.current=`unreachable`,o(`unreachable`);return}try{let e=await R.me();E(e.csrf_token),c(e.admin),f(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof I&&e.status===401){P(),u(null),c(null),x.current=!1,v(!1);let e=z();e&&g(e),b.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),b.current=`unreachable`,o(`unreachable`)}},[E]),M=(0,B.useCallback)(async()=>{b.current=`booting`,o(`booting`),m(null),await j()},[j]);(0,B.useEffect)(()=>{ce({onUnauthorized:()=>{k({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)},onStepUpRequired:()=>T()})},[k,n,T]),(0,B.useEffect)(()=>{if(t)return;let e=!0;return R.health().then(t=>{if(e)return ee(t),R.me()}).then(t=>{e&&t&&(E(t.csrf_token),c(t.admin),f(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof I&&t.status===401){P(),u(null),c(null),x.current=!1,v(!1);let e=z();e&&g(e),b.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;m(n),b.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,E]);let ie=(0,B.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:d,health:p,bootError:te,returnUrl:h,suppressReturnUrlRedirect:_,retryBoot:M,setSession:D,setTotpChallenge:O,clearSession:k,clearReturnUrl:A,clearReturnUrlSuppression:re,syncCsrf:E}),[a,s,l,d,p,te,h,_,M,D,O,k,A,re,E]);return(0,V.jsxs)(H.Provider,{value:ie,children:[e,y?(0,V.jsx)(B.Suspense,{fallback:null,children:(0,V.jsx)(ge,{open:y,requiresTotp:!!s?.totp_enabled,username:s?.username,onSuccess:()=>w(!0),onCancel:()=>w(!1)})}):null]})}function he(){let e=(0,B.useContext)(H);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var B,V,ge,H;function U(){return(U=e((()=>{B=s(),F(),L(),V=c(),r(),ge=(0,B.lazy)(()=>i(()=>import(`./StepUpDialog-BIgroAgY.js`).then(e=>(e.r(),e.n)).then(e=>({default:e.StepUpDialog})),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10]),import.meta.url)),H=(0,B.createContext)(null)})))()}function W(){return(W=e((()=>{s(),F(),_(),j(),L(),U()})))()}function _e(){return(_e=e((()=>{s(),F(),_(),f(),j(),L(),U()})))()}function ve(){return(ve=e((()=>{s(),D(),E(),C(),g(),re(),m(),j(),U(),c()})))()}function ye(){return(ye=e((()=>{E(),k(),T(),M(),m(),j(),W(),c()})))()}function be(){return(be=e((()=>{E(),k(),T(),C(),m(),j(),c()})))()}function xe(){return(xe=e((()=>{fe(),L(),U(),W(),_e(),ve(),ye(),be()})))()}function Se(){let{health:e}=he(),{t}=A(),n=l({...le.health(),initialData:e??void 0}),r=l({...ue.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof I?n.error.code:void 0,message:n.error instanceof I?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,s=r.error?{code:r.error instanceof I?r.error.code:void 0,message:r.error instanceof I?r.error.error:t(`settings.system.databaseLoadError`)}:null,c=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:s,poolUsagePercent:c,refreshDatabase:()=>void r.refetch()}}function Ce(){return(Ce=e((()=>{u(),F(),j(),xe(),de()})))()}function we(){let{t:e}=A(),t=Se();return(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,G.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,G.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,G.jsx)(h,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.healthError?(0,G.jsx)(w,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,G.jsx)(d,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,G.jsx)(d,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,G.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,G.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,G.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,G.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,G.jsx)(h,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,G.jsx)(O,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.databaseError&&!t.database?(0,G.jsx)(w,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,G.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,G.jsx)(w,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,G.jsx)(w,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,G.jsx)(d,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,G.jsx)(d,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,G.jsx)(`div`,{className:`mt-auto`,children:(0,G.jsx)(w,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var G;function Te(){return(Te=e((()=>{te(),j(),Ce(),G=c()})))()}var Ee,K,q,J,Y,X,Z,Q,$,De;function Oe(){return(Oe=e((()=>{n(),x(),ne(),v(),o(),oe(),ie(),xe(),Te(),Ee=c(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=a.meta({title:`Settings/SystemTab`,component:we,parameters:{useMsw:!0},decorators:[e=>(0,Ee.jsx)(me,{skipInitialBoot:!0,children:(0,Ee.jsx)(e,{})})],beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json(ae)),...N)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...N)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json({code:`internal_error`,error:`database status check failed`},{status:500})),...N)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,async()=>(await S(`infinite`),y.json(ae))),...N)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),De=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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