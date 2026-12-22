import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DrgmhDg6.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,t as c}from"./useQuery-D_sfJg_j.js";import{$t as l,Gt as u,_t as d,d as f,f as p,in as m,kr as h,qt as g,t as _,z as v}from"./i18n-eLJ36UmN.js";import{t as y}from"./useSyncedSearchParams-6XCXL9Fa.js";import{n as b,t as x}from"./http-response-BkOidJ8Q.js";import{n as ee,t as S}from"./http-T9733LiY.js";import{n as C,t as w}from"./delay-By76GLbV.js";import{r as T,t as E}from"./handlers-BXYL9j-n.js";import{a as D,c as O}from"./fixtures-CIl3XDD7.js";import{a as k,c as A,d as j,l as te,o as ne}from"./client-BlonVUwP.js";import{a as M,i as N,n as P,r as F,t as re}from"./StepUpDialog-DAWmakYb.js";import{i as I,t as L}from"./settings.queries-D-Ll9Xjj.js";function R(){return(R=e((()=>{M()})))()}function z(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function B(){if(typeof window>`u`)return null;if(h()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return z(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return z(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function ie({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,V.useState)(i),[s,c]=(0,V.useState)(null),[l,u]=(0,V.useState)(null),[d,f]=(0,V.useState)(null),[p,m]=(0,V.useState)(null),[h,g]=(0,V.useState)(null),[_,v]=(0,V.useState)(null),[y,b]=(0,V.useState)(!1),[x,ee]=(0,V.useState)(!1),S=(0,V.useRef)(i),C=(0,V.useRef)(!1),w=(0,V.useRef)(null),T=(0,V.useRef)(null),E=(0,V.useCallback)(e=>{let t=T.current;T.current=null,w.current=null,ee(!1),t?.(e)},[]),D=(0,V.useCallback)(()=>{if(w.current)return w.current;let e=new Promise(e=>{T.current=e});return w.current=e,ee(!0),e},[]),O=(0,V.useCallback)(e=>{te(e),u(e)},[]),A=(0,V.useCallback)((e,t)=>{te(t),u(t),c(e),f(null),g(null),C.current=!1,b(!1),S.current=`authenticated`,o(`authenticated`)},[]),M=(0,V.useCallback)(e=>{f(e),C.current=!1,b(!1);let t=e?`totp_required`:`unauthenticated`;S.current=t,o(t)},[]),N=(0,V.useCallback)(e=>{if(E(!1),k(),u(null),c(null),f(null),e?.preserveReturnUrl){if(!(S.current===`unauthenticated`&&C.current)){C.current=!1,b(!1);let e=B();e&&v(e)}}else C.current=!0,b(!0),v(null);S.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r,E]),P=(0,V.useCallback)(()=>{v(null)},[]),I=(0,V.useCallback)(()=>{C.current=!1,b(!1)},[]),L=(0,V.useCallback)(async()=>{try{let e=await F.health();m(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;g(t),S.current=`unreachable`,o(`unreachable`);return}try{let e=await F.me();O(e.csrf_token),c(e.admin),f(null),C.current=!1,b(!1),S.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof j&&e.status===401){k(),u(null),c(null),C.current=!1,b(!1);let e=B();e&&v(e),S.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;g(t),S.current=`unreachable`,o(`unreachable`)}},[O]),R=(0,V.useCallback)(async()=>{S.current=`booting`,o(`booting`),g(null),await L()},[L]);(0,V.useEffect)(()=>{ne({onUnauthorized:()=>{N({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)},onStepUpRequired:()=>D()})},[N,n,D]),(0,V.useEffect)(()=>{if(t)return;let e=!0;return F.health().then(t=>{if(e)return m(t),F.me()}).then(t=>{e&&t&&(O(t.csrf_token),c(t.admin),f(null),C.current=!1,b(!1),S.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof j&&t.status===401){k(),u(null),c(null),C.current=!1,b(!1);let e=B();e&&v(e),S.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;g(n),S.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,O]);let z=(0,V.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:d,health:p,bootError:h,returnUrl:_,suppressReturnUrlRedirect:y,retryBoot:R,setSession:A,setTotpChallenge:M,clearSession:N,clearReturnUrl:P,clearReturnUrlSuppression:I,syncCsrf:O}),[a,s,l,d,p,h,_,y,R,A,M,N,P,I,O]);return(0,H.jsxs)(U.Provider,{value:z,children:[e,x?(0,H.jsx)(re,{open:x,requiresTotp:!!s?.totp_enabled,username:s?.username,onSuccess:()=>E(!0),onCancel:()=>E(!1)}):null]})}function ae(){let e=(0,V.useContext)(U);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var V,H,U;function W(){return(W=e((()=>{V=a(),A(),M(),P(),H=o(),U=(0,V.createContext)(null)})))()}function oe(){return(oe=e((()=>{a(),A(),y(),_(),M(),W()})))()}function se(){return(se=e((()=>{a(),A(),y(),p(),_(),M(),W()})))()}function ce(){return(ce=e((()=>{a(),m(),p(),_(),W(),o()})))()}function le(){return(le=e((()=>{p(),_(),oe(),o()})))()}function ue(){return(ue=e((()=>{p(),_(),o()})))()}function de(){return(de=e((()=>{R(),M(),W(),oe(),se(),ce(),le(),P(),ue()})))()}function fe(){let{health:e}=ae(),{t}=f(),n=s({...N.health(),initialData:e??void 0}),r=s({...I.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof j?n.error.code:void 0,message:n.error instanceof j?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,c=r.error?{code:r.error instanceof j?r.error.code:void 0,message:r.error instanceof j?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:c,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function pe(){return(pe=e((()=>{c(),A(),_(),de(),L()})))()}function me(){let{t:e}=f(),t=fe();return(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,G.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,G.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,G.jsx)(v,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`})]}):t.healthError?(0,G.jsx)(g,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,G.jsx)(d,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,G.jsx)(d,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,G.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,G.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,G.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,G.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,G.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,G.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,G.jsx)(v,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,G.jsx)(l,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`}),(0,G.jsx)(u,{variant:`row`})]}):t.databaseError&&!t.database?(0,G.jsx)(g,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,G.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,G.jsx)(g,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,G.jsx)(g,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,G.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,G.jsx)(d,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,G.jsx)(d,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,G.jsx)(d,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,G.jsx)(d,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,G.jsx)(`div`,{className:`mt-auto`,children:(0,G.jsx)(g,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var G;function he(){return(he=e((()=>{p(),_(),pe(),G=o()})))()}var ge,K,q,J,Y,X,Z,Q,$,_e;function ve(){return(ve=e((()=>{n(),C(),ee(),b(),i(),O(),T(),de(),he(),ge=o(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=r.meta({title:`Settings/SystemTab`,component:me,parameters:{useMsw:!0},decorators:[e=>(0,ge.jsx)(ie,{skipInitialBoot:!0,children:(0,ge.jsx)(e,{})})],beforeEach({msw:e}){e.use(S.get(`/api/v1/system/database`,()=>x.json(D)),...E)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/system/database`,()=>x.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...E)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(S.get(`/api/v1/system/database`,()=>x.json({code:`internal_error`,error:`database status check failed`},{status:500})),...E)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(S.get(`/api/v1/system/database`,async()=>(await w(`infinite`),x.json(D))),...E)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),_e=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...$.input.parameters?.docs?.source}}}})))()}ve();export{Y as Degraded,J as Healthy,Q as Loading,$ as MobileViewport,X as RequestError,Z as RussianLocale,_e as __namedExportsOrder};