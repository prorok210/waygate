import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BzZGTXYO.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,r as s}from"./useMutation-D1CYpFkc.js";import{mt as c,q as l,t as u,y as d}from"./ui-BiNHmG-p.js";import{C as f,O as p}from"./queryKeys-Ck_oXxDi.js";import{H as m,Li as h,p as g,t as _}from"./i18n-CzhCAfmZ.js";import{i as v,n as y,t as b}from"./auth-BJOqqSGD.js";import{n as x,t as S}from"./http-response-BkOidJ8Q.js";import{n as C,t as w}from"./http-T9733LiY.js";import{n as T,t as E}from"./delay-By76GLbV.js";import{r as D,t as O}from"./handlers-CQgeD5O_.js";import{a as k,c as A}from"./fixtures-BzAWiTYN.js";import{n as j}from"./auth.queries-U_tDVN4V.js";import{r as M,t as N}from"./settings.queries-DeytaNaP.js";function P(){let{health:e}=v(),{t}=g(),n=o({...j.health(),initialData:e??void 0}),r=o({...M.database()}),i=n.data,a=n.error&&!i?{code:n.error instanceof p?n.error.code:void 0,message:n.error instanceof p?n.error.error:t(`settings.system.healthLoadError`)}:null,s=r.data,c=r.error?{code:r.error instanceof p?r.error.code:void 0,message:r.error instanceof p?r.error.error:t(`settings.system.databaseLoadError`)}:null,l=s&&s.pool.max_conns>0?Math.min(100,Math.round(s.pool.acquired_conns/s.pool.max_conns*100)):0;return{health:i,isHealthy:i?.status===`ok`,isHealthLoading:n.isLoading&&!i,healthError:a,retryHealth:()=>void n.refetch(),database:s,isDatabaseHealthy:s?.status===`ok`,isDatabaseLoading:r.isLoading&&!s,isDatabaseRefreshing:r.isFetching&&!!s,databaseError:c,poolUsagePercent:l,refreshDatabase:()=>void r.refetch()}}function F(){return(F=e((()=>{s(),f(),_(),b(),N()})))()}function I(){let{t:e}=g(),t=P();return(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 lg:grid-cols-12`,children:[(0,L.jsxs)(`section`,{"aria-labelledby":`system-runtime-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,L.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,L.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,L.jsx)(`h2`,{id:`system-runtime-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.runtimeHeading`)}),(0,L.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.runtimeDescription`)})]}),t.health?(0,L.jsx)(`div`,{className:`flex shrink-0 items-center`,children:(0,L.jsx)(d,{variant:t.isHealthy?`up`:`degraded`,label:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status})}):null]}),t.isHealthLoading?(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`})]}):t.healthError?(0,L.jsx)(m,{severity:`error`,code:t.healthError.code,message:t.healthError.message,action:{label:e(`settings.retry`),onClick:t.retryHealth}}):t.health?(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,L.jsx)(l,{label:e(`settings.system.tileStatus`),value:t.isHealthy?e(`settings.system.healthyBadge`):t.health.status,tone:t.isHealthy?`ok`:`warn`}),(0,L.jsx)(l,{label:e(`settings.system.tileVersion`),value:t.health.version||`dev`}),(0,L.jsx)(l,{label:e(`settings.system.tileBuildCommit`),value:t.health.commit||e(`settings.system.unknownCommit`)}),(0,L.jsx)(l,{label:e(`settings.system.tileEmbeddedWeb`),value:t.health.web_embedded?e(`settings.system.embeddedValue`):e(`settings.system.externalValue`)})]}):null]}),(0,L.jsxs)(`section`,{"aria-labelledby":`system-database-heading`,className:`waygate-card flex flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5 sm:p-6 lg:col-span-6`,children:[(0,L.jsxs)(`div`,{className:`flex flex-col gap-3 border-b border-line-divider pb-4 sm:flex-row sm:items-start sm:justify-between`,children:[(0,L.jsxs)(`div`,{className:`flex min-w-0 flex-col gap-1 sm:flex-1`,children:[(0,L.jsx)(`h2`,{id:`system-database-heading`,className:`type-heading-display text-fg`,children:e(`settings.system.databaseHeading`)}),(0,L.jsx)(`p`,{className:`type-body text-fg-secondary`,children:e(`settings.system.databaseDescription`)})]}),(0,L.jsxs)(`div`,{className:`flex shrink-0 items-center gap-2`,children:[t.database?(0,L.jsx)(d,{variant:t.isDatabaseHealthy?`up`:`degraded`,label:t.isDatabaseHealthy?e(`settings.system.databaseHealthyBadge`):e(`settings.system.databaseDegradedBadge`)}):null,(0,L.jsx)(h,{variant:`secondary`,size:`sm`,loading:t.isDatabaseRefreshing,onClick:t.refreshDatabase,children:e(`settings.system.databaseRefreshButton`)})]})]}),t.isDatabaseLoading?(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`}),(0,L.jsx)(c,{variant:`row`})]}):t.databaseError&&!t.database?(0,L.jsx)(m,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.database?(0,L.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[t.databaseError?(0,L.jsx)(m,{severity:`error`,code:t.databaseError.code,message:t.databaseError.message,action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}):t.isDatabaseHealthy?null:(0,L.jsx)(m,{severity:`warning`,message:e(`settings.system.databaseDegradedNotice`),action:{label:e(`settings.retry`),onClick:t.refreshDatabase}}),(0,L.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-2`,children:[(0,L.jsx)(l,{label:e(`settings.system.tileEngine`),value:e(`settings.system.enginePostgresql`),tone:t.isDatabaseHealthy?`ok`:`warn`}),(0,L.jsx)(l,{label:e(`settings.system.tileServerVersion`),value:t.database.server_version||`—`}),(0,L.jsx)(l,{label:e(`settings.system.tileSchemaVersion`),value:t.database.schema_version>0?`v${t.database.schema_version}`:`—`}),(0,L.jsx)(l,{label:e(`settings.system.tilePoolConnections`),value:`${t.database.pool.acquired_conns} / ${t.database.pool.max_conns}`,secondary:e(`settings.system.poolSecondary`,{idle:t.database.pool.idle_conns,total:t.database.pool.total_conns}),meter:t.database.pool.max_conns>0?{percent:t.poolUsagePercent,autoEscalate:!0}:void 0})]})]}):null,(0,L.jsx)(`div`,{className:`mt-auto`,children:(0,L.jsx)(m,{severity:`info`,message:e(`settings.system.databaseBackupNotice`)})})]})]})}var L;function R(){return(R=e((()=>{u(),_(),F(),L=a()})))()}var z,B,V,H,U,W,G,K,q,J;function Y(){return(Y=e((()=>{n(),T(),C(),x(),i(),A(),D(),b(),R(),z=a(),t(),{expect:B}=__STORYBOOK_MODULE_TEST__,V=r.meta({title:`Settings/SystemTab`,component:I,parameters:{useMsw:!0},decorators:[e=>(0,z.jsx)(y,{skipInitialBoot:!0,children:(0,z.jsx)(e,{})})],beforeEach({msw:e}){e.use(w.get(`/api/v1/system/database`,()=>S.json(k)),...O)}}),H=V.story({play:async({canvas:e})=>{await B(await e.findByText(`PostgreSQL`)).toBeVisible(),await B(e.getByText(`17.4`)).toBeVisible(),await B(e.getByText(`v1`)).toBeVisible(),await B(e.getByText(`2 / 25`)).toBeVisible(),await B(e.getByText(/pg_dump/i)).toBeVisible()}}),U=V.story({beforeEach({msw:e}){e.use(w.get(`/api/v1/system/database`,()=>S.json({engine:`postgresql`,status:`degraded`,server_version:``,schema_version:0,pool:{acquired_conns:0,idle_conns:0,total_conns:0,max_conns:25}})),...O)},play:async({canvas:e})=>{await B(await e.findByText(`Degraded`)).toBeVisible(),await B(e.getByText(/reported a degraded state/i)).toBeVisible(),await B(e.getByText(`0 / 25`)).toBeVisible()}}),W=V.story({beforeEach({msw:e}){e.use(w.get(`/api/v1/system/database`,()=>S.json({code:`internal_error`,error:`database status check failed`},{status:500})),...O)},play:async({canvas:e})=>{await B(await e.findByText(/database status check failed/i)).toBeVisible(),await B(e.getByRole(`button`,{name:`Retry`})).toBeVisible()}}),G=V.story({globals:{locale:`ru`},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:/База данных PostgreSQL/i})).toBeVisible(),await B(await e.findByText(`17.4`)).toBeVisible(),await B(e.getByText(`v1`)).toBeVisible()}}),K=V.story({parameters:{skipQuerySettle:!0},beforeEach({msw:e}){e.use(w.get(`/api/v1/system/database`,async()=>(await E(`infinite`),S.json(k))),...O)},play:async({canvas:e})=>{await B(await e.findByRole(`heading`,{name:`PostgreSQL Database`})).toBeVisible(),await B(e.queryByText(`17.4`)).not.toBeInTheDocument()}}),q=V.story({parameters:{viewport:{options:{mobile390:{name:`Mobile 390×844`,styles:{width:`390px`,height:`844px`},type:`mobile`}}}},globals:{viewport:{value:`mobile390`,isRotated:!1}},play:async({canvas:e})=>{await B(await e.findByText(`PostgreSQL`)).toBeVisible(),await B(e.getByText(`2 / 25`)).toBeVisible()}}),J=[`Healthy`,`Degraded`,`RequestError`,`RussianLocale`,`Loading`,`MobileViewport`],H.input.parameters={...H.input.parameters,docs:{...H.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
    await expect(canvas.getByText(/pg_dump/i)).toBeVisible();
  },
})`,...H.input.parameters?.docs?.source}}},U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: /База данных PostgreSQL/i })).toBeVisible();
    await expect(await canvas.findByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...K.input.parameters?.docs?.source}}},q.input.parameters={...q.input.parameters,docs:{...q.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...q.input.parameters?.docs?.source}}}})))()}Y();export{U as Degraded,H as Healthy,K as Loading,q as MobileViewport,W as RequestError,G as RussianLocale,J as __namedExportsOrder};