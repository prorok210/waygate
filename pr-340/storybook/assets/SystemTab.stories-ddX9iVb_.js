const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["./StepUpDialog-CSYMKU2t.js","./rolldown-runtime-Dxh6kD9_.js","./react-Dl6wxFMh.js","./jsx-runtime-DclU3Yl9.js","./i18n-K_NnnFAP.js","./preload-helper-DT1md7C8.js","./react-dom-BvqlQQhm.js","./keyboard-Cwd8I1-S.js","./client-BlonVUwP.js","./auth.queries-Ber5E_L8.js","./queryKeys-CLn80M88.js"])))=>i.map(i=>d[i]);
import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preload-helper-DT1md7C8.js";import{n as a,t as o}from"./preview-Bmw6Je9U.js";import{t as s}from"./react-Dl6wxFMh.js";import{t as c}from"./jsx-runtime-DclU3Yl9.js";import{i as l,r as u}from"./useMutation-C-dV1K9C.js";import{$t as ee,K as d,Zt as f,a as te,pt as p,t as m,v as h,y as g}from"./ui-19s4JyCt.js";import{t as _}from"./useSyncedSearchParams-D8NgPUCp.js";import{n as v,t as y}from"./http-response-BkOidJ8Q.js";import{n as ne,t as b}from"./http-T9733LiY.js";import{n as x,t as S}from"./delay-By76GLbV.js";import{D as C,I as w,L as T,St as E,Tt as re,bt as ie,j as D,p as O,pa as k,t as A,w as j}from"./i18n-K_NnnFAP.js";import{r as ae,t as M}from"./handlers-CVxXVFLa.js";import{a as oe,c as se}from"./fixtures-D6Ap_CZX.js";import{a as N,c as P,d as F,l as ce,o as le}from"./client-BlonVUwP.js";import{n as ue,r as I,t as L}from"./auth.queries-Ber5E_L8.js";import{i as de,t as fe}from"./settings.queries-D-Ll9Xjj.js";function pe(){return(pe=e((()=>{I()})))()}function me(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function R(){if(typeof window>`u`)return null;if(ee()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return me(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return me(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function he({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,z.useState)(i),[s,c]=(0,z.useState)(null),[l,u]=(0,z.useState)(null),[ee,d]=(0,z.useState)(null),[f,te]=(0,z.useState)(null),[p,m]=(0,z.useState)(null),[h,g]=(0,z.useState)(null),[_,v]=(0,z.useState)(!1),[y,ne]=(0,z.useState)(!1),b=(0,z.useRef)(i),x=(0,z.useRef)(!1),S=(0,z.useRef)(null),C=(0,z.useRef)(null),w=(0,z.useCallback)(e=>{let t=C.current;C.current=null,S.current=null,ne(!1),t?.(e)},[]),T=(0,z.useCallback)(()=>{if(S.current)return S.current;let e=new Promise(e=>{C.current=e});return S.current=e,ne(!0),e},[]),E=(0,z.useCallback)(e=>{ce(e),u(e)},[]),re=(0,z.useCallback)((e,t)=>{ce(t),u(t),c(e),d(null),m(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`)},[]),ie=(0,z.useCallback)(e=>{d(e),x.current=!1,v(!1);let t=e?`totp_required`:`unauthenticated`;b.current=t,o(t)},[]),D=(0,z.useCallback)(e=>{if(w(!1),N(),u(null),c(null),d(null),e?.preserveReturnUrl){if(!(b.current===`unauthenticated`&&x.current)){x.current=!1,v(!1);let e=R();e&&g(e)}}else x.current=!0,v(!0),g(null);b.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r,w]),O=(0,z.useCallback)(()=>{g(null)},[]),k=(0,z.useCallback)(()=>{x.current=!1,v(!1)},[]),A=(0,z.useCallback)(async()=>{try{let e=await L.health();te(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),b.current=`unreachable`,o(`unreachable`);return}try{let e=await L.me();E(e.csrf_token),c(e.admin),d(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof F&&e.status===401){N(),u(null),c(null),x.current=!1,v(!1);let e=R();e&&g(e),b.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;m(t),b.current=`unreachable`,o(`unreachable`)}},[E]),j=(0,z.useCallback)(async()=>{b.current=`booting`,o(`booting`),m(null),await A()},[A]);(0,z.useEffect)(()=>{le({onUnauthorized:()=>{D({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)},onStepUpRequired:()=>T()})},[D,n,T]),(0,z.useEffect)(()=>{if(t)return;let e=!0;return L.health().then(t=>{if(e)return te(t),L.me()}).then(t=>{e&&t&&(E(t.csrf_token),c(t.admin),d(null),x.current=!1,v(!1),b.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof F&&t.status===401){N(),u(null),c(null),x.current=!1,v(!1);let e=R();e&&g(e),b.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;m(n),b.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,E]);let ae=(0,z.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:ee,health:f,bootError:p,returnUrl:h,suppressReturnUrlRedirect:_,retryBoot:j,setSession:re,setTotpChallenge:ie,clearSession:D,clearReturnUrl:O,clearReturnUrlSuppression:k,syncCsrf:E}),[a,s,l,ee,f,p,h,_,j,re,ie,D,O,k,E]);return(0,B.jsxs)(V.Provider,{value:ae,children:[e,y?(0,B.jsx)(z.Suspense,{fallback:null,children:(0,B.jsx)(_e,{open:y,requiresTotp:!!s?.totp_enabled,username:s?.username,onSuccess:()=>w(!0),onCancel:()=>w(!1)})}):null]})}function ge(){let e=(0,z.useContext)(V);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var z,B,_e,V;function H(){return(H=e((()=>{z=s(),P(),I(),B=c(),r(),_e=(0,z.lazy)(()=>i(()=>import(`./StepUpDialog-CSYMKU2t.js`).then(e=>(e.r(),e.n)).then(e=>({default:e.StepUpDialog})),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10]),import.meta.url)),V=(0,z.createContext)(null)})))()}function U(){return(U=e((()=>{s(),P(),_(),A(),I(),H()})))()}function ve(){return(ve=e((()=>{s(),P(),_(),te(),A(),I(),H()})))()}function ye(){return(ye=e((()=>{s(),re(),E(),C(),g(),k(),f(),A(),H(),c()})))()}function be(){return(be=e((()=>{E(),D(),T(),j(),f(),A(),U(),c()})))()}function xe(){return(xe=e((()=>{E(),D(),T(),C(),f(),A(),c()})))()}function W(){return(W=e((()=>{pe(),I(),H(),U(),ve(),ye(),be(),xe()})))()}function Se(){let{health:e}=ge(),{t}=O(),n=l({...ue.health(),initialData:e??void 0}),r=l({...de.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof F?n.error.code:void 0,message:n.error instanceof F?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,s=r.error?{code:r.error instanceof F?r.error.code:void 0,message:r.error instanceof F?r.error.error:t(`settings.system.databaseLoadError`)}:null,c=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:s,poolUsagePercent:c,refreshDatabase:()=>void r.refetch()}}function Ce(){return(Ce=e((()=>{u(),P(),A(),W(),fe()})))()}function we(){let{t:e}=O(),t=Se();return(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,G.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,G.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,G.jsx)(h,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.healthError?(0,G.jsx)(w,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,G.jsx)(d,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,G.jsx)(d,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,G.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,G.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,G.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,G.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,G.jsx)(h,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,G.jsx)(ie,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`}),(0,G.jsx)(p,{variant:`row`})]}):t.databaseError&&!t.database?(0,G.jsx)(w,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,G.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,G.jsx)(w,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,G.jsx)(w,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,G.jsx)(d,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,G.jsx)(d,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,G.jsx)(`div`,{className:`mt-auto`,children:(0,G.jsx)(w,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var G;function Te(){return(Te=e((()=>{m(),A(),Ce(),G=c()})))()}var Ee,K,q,J,Y,X,Z,Q,$,De;function Oe(){return(Oe=e((()=>{n(),x(),ne(),v(),o(),se(),ae(),W(),Te(),Ee=c(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=a.meta({title:`Settings/SystemTab`,component:we,parameters:{useMsw:!0},decorators:[e=>(0,Ee.jsx)(he,{skipInitialBoot:!0,children:(0,Ee.jsx)(e,{})})],beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json(oe)),...M)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...M)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,()=>y.json({code:`internal_error`,error:`database status check failed`},{status:500})),...M)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(b.get(`/api/v1/system/database`,async()=>(await S(`infinite`),y.json(oe))),...M)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),De=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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