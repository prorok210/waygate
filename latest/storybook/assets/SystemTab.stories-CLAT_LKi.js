import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Ft as r,Pt as i,a,i as o,n as s,nn as c,t as l,tn as u}from"./preview-BZxoqmNO.js";import{t as d}from"./react-Dl6wxFMh.js";import{t as f}from"./jsx-runtime-DclU3Yl9.js";import{a as p,c as m}from"./fixtures-BbhOHahP.js";import{Br as h,Bt as g,Ci as _,Dr as v,Fr as ee,Ht as y,Jt as b,Lr as x,Mr as S,Or as C,P as w,Pr as T,Rr as te,Zt as E,c as D,ft as O,t as k,vr as A}from"./i18n-DGls51_H.js";import{t as j}from"./useSyncedSearchParams-BkWPaXjY.js";import{i as M,r as N}from"./is-common-asset-request-Bln-NyXz.js";import{n as ne,t as re}from"./delay-C8O3304M.js";import{i as ie,t as ae}from"./settings.queries-o0Y12DlO.js";var P,oe,F,I,se;function L(){return(L=e((()=>{x(),P=C(`auth`),oe=C(`health`),F={health:()=>oe.all,me:()=>P.of(`me`),sessions:()=>P.of(`sessions`)},I={health:e=>S.get(`/api/v1/health`,e),me:e=>S.get(`/api/v1/auth/me`,e),login:e=>S.post(`/api/v1/auth/login`,e),verifyTotp:e=>S.post(`/api/v1/auth/totp`,e),logout:()=>S.post(`/api/v1/auth/logout`),setupTotp:()=>S.post(`/api/v1/auth/totp/setup`),enableTotp:e=>S.post(`/api/v1/auth/totp/enable`,e),disableTotp:e=>S.post(`/api/v1/auth/totp/disable`,e),changePassword:e=>S.post(`/api/v1/auth/change-password`,e),listSessions:e=>S.get(`/api/v1/auth/sessions`,e),revokeSession:e=>S.delete(`/api/v1/auth/sessions/${encodeURIComponent(e)}`),revokeOtherSessions:()=>S.post(`/api/v1/auth/sessions/revoke-others`)},se={health:()=>_({queryKey:F.health(),queryFn:({signal:e})=>I.health({signal:e})}),me:()=>_({queryKey:F.me(),queryFn:({signal:e})=>I.me({signal:e})}),sessions:()=>_({queryKey:F.sessions(),queryFn:({signal:e})=>I.listSessions({signal:e})})}})))()}function ce(){return(ce=e((()=>{L()})))()}function le(e){let t=e.toLowerCase();return t===``||t===`/login`||t.startsWith(`/login/`)||t===`/totp`||t.startsWith(`/totp/`)}function R(){if(typeof window>`u`)return null;if(A()){let e=window.location.hash.startsWith(`#`)?window.location.hash.slice(1):``;if(e===``||e===`/`)return null;let t=e.startsWith(`/`)?e:`/${e}`;return le(t.split(/[?#]/)[0]||`/`)?null:t}let{pathname:e,search:t,hash:n}=window.location;return le(e)||e===`/`&&t===``&&n===``?null:`${e}${t}${n}`}function ue({children:e,skipInitialBoot:t=!1,onSyncWarning:n,onSessionCleared:r}){let i=t?`unauthenticated`:`booting`,[a,o]=(0,z.useState)(i),[s,c]=(0,z.useState)(null),[l,u]=(0,z.useState)(null),[d,f]=(0,z.useState)(null),[p,m]=(0,z.useState)(null),[g,_]=(0,z.useState)(null),[v,y]=(0,z.useState)(null),[b,x]=(0,z.useState)(!1),S=(0,z.useRef)(i),C=(0,z.useRef)(!1),w=(0,z.useCallback)(e=>{te(e),u(e)},[]),E=(0,z.useCallback)((e,t)=>{te(t),u(t),c(e),f(null),_(null),C.current=!1,x(!1),S.current=`authenticated`,o(`authenticated`)},[]),D=(0,z.useCallback)(e=>{f(e),C.current=!1,x(!1);let t=e?`totp_required`:`unauthenticated`;S.current=t,o(t)},[]),O=(0,z.useCallback)(e=>{if(T(),u(null),c(null),f(null),e?.preserveReturnUrl){if(!(S.current===`unauthenticated`&&C.current)){C.current=!1,x(!1);let e=R();e&&y(e)}}else C.current=!0,x(!0),y(null);S.current=`unauthenticated`,o(`unauthenticated`),r?.()},[r]),k=(0,z.useCallback)(()=>{y(null)},[]),A=(0,z.useCallback)(()=>{C.current=!1,x(!1)},[]),j=(0,z.useCallback)(async()=>{try{let e=await I.health();m(e)}catch(e){let t=e instanceof Error?e.message:`Control plane unreachable`;_(t),S.current=`unreachable`,o(`unreachable`);return}try{let e=await I.me();w(e.csrf_token),c(e.admin),f(null),C.current=!1,x(!1),S.current=`authenticated`,o(`authenticated`)}catch(e){if(e instanceof h&&e.status===401){T(),u(null),c(null),C.current=!1,x(!1);let e=R();e&&y(e),S.current=`unauthenticated`,o(`unauthenticated`);return}let t=e instanceof Error?e.message:`Control plane unreachable`;_(t),S.current=`unreachable`,o(`unreachable`)}},[w]),M=(0,z.useCallback)(async()=>{S.current=`booting`,o(`booting`),_(null),await j()},[j]);(0,z.useEffect)(()=>{ee({onUnauthorized:()=>{O({preserveReturnUrl:!0})},onCsrfRotated:e=>{u(e)},onSyncWarning:e=>{n?.(e)}})},[O,n]),(0,z.useEffect)(()=>{if(t)return;let e=!0;return I.health().then(t=>{if(e)return m(t),I.me()}).then(t=>{e&&t&&(w(t.csrf_token),c(t.admin),f(null),C.current=!1,x(!1),S.current=`authenticated`,o(`authenticated`))}).catch(t=>{if(!e)return;if(t instanceof h&&t.status===401){T(),u(null),c(null),C.current=!1,x(!1);let e=R();e&&y(e),S.current=`unauthenticated`,o(`unauthenticated`);return}let n=t instanceof Error?t.message:`Control plane unreachable`;_(n),S.current=`unreachable`,o(`unreachable`)}),()=>{e=!1}},[t,w]);let N=(0,z.useMemo)(()=>({status:a,admin:s,csrfToken:l,totpChallenge:d,health:p,bootError:g,returnUrl:v,suppressReturnUrlRedirect:b,retryBoot:M,setSession:E,setTotpChallenge:D,clearSession:O,clearReturnUrl:k,clearReturnUrlSuppression:A,syncCsrf:w}),[a,s,l,d,p,g,v,b,M,E,D,O,k,A,w]);return(0,fe.jsx)(B.Provider,{value:N,children:e})}function de(){let e=(0,z.useContext)(B);if(!e)throw Error(`useAuth must be used within an AuthProvider`);return e}var z,fe,B;function V(){return(V=e((()=>{z=d(),x(),L(),fe=f(),B=(0,z.createContext)(null)})))()}function H(){return(H=e((()=>{d(),x(),j(),k(),L(),V()})))()}function pe(){return(pe=e((()=>{d(),x(),j(),D(),k(),L(),V()})))()}function me(){return(me=e((()=>{d(),E(),D(),k(),V(),f()})))()}function he(){return(he=e((()=>{D(),k(),H(),f()})))()}function ge(){return(ge=e((()=>{D(),k(),f()})))()}function U(){return(U=e((()=>{ce(),L(),V(),H(),pe(),me(),he(),ge()})))()}function _e(){let{health:e}=de(),{t}=v(),n=c({...se.health(),initialData:e??void 0}),r=c({...ie.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof h?n.error.code:void 0,message:n.error instanceof h?n.error.error:t(`settings.system.healthLoadError`)}:null,o=r.data,s=r.error?{code:r.error instanceof h?r.error.code:void 0,message:r.error instanceof h?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=o&&o.pool.max_conns>0?Math.min(100,Math.round(o.pool.acquired_conns/o.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:o,isDatabaseHealthy:o?.status===`ok`,isDatabaseLoading:r.isLoading&&!o,isDatabaseRefreshing:r.isFetching&&!!o,databaseError:s,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function ve(){return(ve=e((()=>{u(),x(),k(),U(),ae()})))()}function ye(){let{t:e}=v(),t=_e();return(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,W.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,W.jsxs)(`div`,{className:`flex flex-wrap items-center justify-between gap-2 border-b border-line-divider pb-4`,children:[(0,W.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,W.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,W.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,W.jsx)(w,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status}):null]}),t.isHealthLoading?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`})]}):t.healthError?(0,W.jsx)(y,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(O,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,W.jsx)(O,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,W.jsx)(O,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,W.jsx)(O,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,W.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,W.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,W.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,W.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,W.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,W.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,W.jsx)(w,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,W.jsx)(b,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`}),(0,W.jsx)(g,{variant:`row`})]}):t.databaseError&&!t.database?(0,W.jsx)(y,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,W.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,W.jsx)(y,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,W.jsx)(y,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,W.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,W.jsx)(O,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,W.jsx)(O,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,W.jsx)(O,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,W.jsx)(O,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,W.jsx)(`div`,{className:`mt-auto`,children:(0,W.jsx)(y,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var W;function be(){return(be=e((()=>{D(),k(),ve(),W=f()})))()}var G,K,q,J,Y,X,Z,Q,$,xe;function Se(){return(Se=e((()=>{n(),ne(),r(),M(),l(),m(),a(),U(),be(),G=f(),t(),{expect:K}=__STORYBOOK_MODULE_TEST__,q=s.meta({title:`Settings/SystemTab`,component:ye,decorators:[e=>(0,G.jsx)(ue,{skipInitialBoot:!0,children:(0,G.jsx)(e,{})})],beforeEach({msw:e}){e.use(i.get(`/api/v1/system/database`,()=>N.json(p)),...o)}}),J=q.story({play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible(),await K(e.getByText(/pg_dump/i)).toBeVisible()}}),Y=q.story({beforeEach({msw:e}){e.use(i.get(`/api/v1/system/database`,()=>N.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...o)},play:async({canvas:e})=>{await K(await e.findByText(`Degraded`)).toBeVisible(),await K(e.getByText(/reported a degraded state/i)).toBeVisible(),await K(e.getByText(`0 / 25`)).toBeVisible()}}),X=q.story({beforeEach({msw:e}){e.use(i.get(`/api/v1/system/database`,()=>N.json({code:`internal_error`,error:`database status check failed`},{status:500})),...o)},play:async({canvas:e})=>{await K(await e.findByText(/database status check failed/i)).toBeVisible(),await K(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),Z=q.story({globals:{locale:`ru`},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await K(await e.findByText(`17.4`)).toBeVisible(),await K(e.getByText(`v1`)).toBeVisible()}}),Q=q.story({beforeEach({msw:e}){e.use(i.get(`/api/v1/system/database`,async()=>(await re(`infinite`),N.json(p))),...o)},play:async({canvas:e})=>{await K(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await K(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),$=q.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await K(await e.findByText(`PostgreSQL`)).toBeVisible(),await K(e.getByText(`2 / 25`)).toBeVisible()}}),xe=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],J.input.parameters={...J.input.parameters,docs:{...J.input.parameters?.docs,source:{originalSource:`meta.story({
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