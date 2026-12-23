import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DUL9pP7z.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{I as o,R as s,Wt as c,_ as l,mt as u,t as d,tt as f,vt as p}from"./ui-CI1j276j.js";import{i as m,n as h,s as g,t as _}from"./overview-CP540PK-.js";import{U as v,m as y,ns as b,t as x}from"./i18n-z7zUxrQ2.js";import{n as S,t as C}from"./useNavigate-CVfWlcsX.js";import{a as w,t as T}from"./auth-Cg6eBW91.js";import{n as E,t as D}from"./http-response-BkOidJ8Q.js";import{n as O,t as k}from"./http-T9733LiY.js";import{r as A,t as j}from"./handlers-Cg644OOV.js";import{i as M,s as N}from"./chains-VttrkXyQ.js";import{t as P}from"./LiveFleetList-BKL6xAQo.js";import{t as F}from"./OverviewKpiGrid-DLdlJhFU.js";import{t as I}from"./OverviewTelemetryCard-BCdvfGpp.js";function L({onAddNode:e}){let t=S(),{t:n}=y(),{canMutate:r}=w(),i=g();return(0,R.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,R.jsx)(l,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:o(i.freshTs,!0),sse:i.sseStatusLabel})}),i.overviewError?(0,R.jsx)(v,{severity:`error`,code:n(`overview.fetchErrorCode`),message:i.overviewError,action:{label:n(`overview.retry`),onClick:i.refetchOverview}}):null,i.isInitialLoading?(0,R.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-3 xl:col-span-12 xl:grid-cols-5`,children:Array.from({length:5},(e,t)=>(0,R.jsx)(u,{variant:`card`},t))}),(0,R.jsx)(u,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-12`}),(0,R.jsx)(u,{variant:`row`,className:`col-span-1 h-64 md:col-span-8 xl:col-span-4`}),(0,R.jsx)(u,{variant:`row`,className:`col-span-1 h-64 md:col-span-4 xl:col-span-4`}),(0,R.jsx)(u,{variant:`row`,className:`col-span-1 h-64 md:col-span-4 xl:col-span-4`})]}):(0,R.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(F,{aggregates:i.fleetAggregates,traffic:i.trafficSummary,subscriptions:i.subCounts,alerts:i.alertSummary}),!i.overviewError&&i.nodes.length===0?(0,R.jsx)(f,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,R.jsx)(c,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:r?{label:n(`overview.addNodeCta`),leftIcon:(0,R.jsx)(b,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})}:void 0,secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/settings`,search:{tab:`dns`}})}}):null,(0,R.jsx)(I,{className:`col-span-1 md:col-span-8 xl:col-span-12`,nodes:i.nodes,selectedTarget:i.effectiveTarget,onSelectTarget:i.setSelectedTarget,activeMetric:i.activeMetric,onMetricChange:i.setActiveMetric,range:i.range,onRangeChange:i.setRange,series:i.chartSeries,labels:i.chartLabels,tabs:i.chartTabs,loading:i.timeseriesLoading,error:i.timeseriesError,onRetry:i.refetchTimeseries}),(0,R.jsx)(P,{className:`col-span-1 md:col-span-8 xl:col-span-4`,rows:i.visibleFleetRows,totalNodesCount:i.nodes.length,enabledNodesCount:i.fleetAggregates.enabledCount,scope:i.fleetScope,onScopeChange:i.setFleetScope,washedNodeIds:i.washedNodeIds,reducedMotion:i.reducedMotion,busyActions:i.nodeBusyActions,rowErrors:i.nodeRowErrors,onSyncNode:i.syncNode,onRequestRestart:i.setRestartTarget,canMutate:r,error:i.overviewError,onRetry:i.refetchOverview}),(0,R.jsx)(m,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:i.alertSummary.firing,resolvedEvents:i.alertSummary.resolved,activeMutes:i.activeMutes,mutedAlertIds:i.mutedAlertIds,mutingAlertId:i.mutingAlertId,washedAlertIds:i.washedAlertIds,reducedMotion:i.reducedMotion,totalNodesCount:i.nodes.length,needsAttentionCount:i.fleetAggregates.needsAttentionCount,unmutedFiringCount:i.alertSummary.unmutedFiringCount,onMuteAlert1h:i.muteAlert1h,canMutate:r}),(0,R.jsx)(h,{className:`col-span-1 md:col-span-4 xl:col-span-4`,entries:i.recentAudit,loading:i.auditLoading,error:i.auditError,onRetry:i.refetchAudit})]}),(0,R.jsx)(p,{open:i.restartTarget!==null,onOpenChange:e=>!e&&!i.restarting&&i.setRestartTarget(null),variant:`destructive`,title:i.restartTarget?n(`overview.restartTitle`,{name:i.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:i.restarting,onConfirm:i.confirmRestartNode})]})}var R;function z(){return(z=e((()=>{C(),s(),d(),x(),T(),_(),R=a()})))()}var B,V,H,U,W,G,K,q;function J(){return(J=e((()=>{n(),O(),E(),i(),A(),M(),z(),B=a(),t(),{expect:V}=__STORYBOOK_MODULE_TEST__,H=r.meta({title:`Pages/OverviewPage`,component:L,parameters:{layout:`padded`,useMsw:!0},decorators:[e=>(0,B.jsx)(N,{enabled:!1,children:(0,B.jsx)(e,{})})],beforeEach({msw:e}){e.use(...j)}}),U=H.story({play:async({canvas:e})=>{await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await V(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await V(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await V(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),W=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/metrics/summary`,()=>D.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),k.get(`/api/v1/nodes`,()=>D.json({items:[]})),k.get(`/api/v1/gateways`,()=>D.json({items:[]})),k.get(`/api/v1/alerts/events`,()=>D.json({items:[]})),k.get(`/api/v1/alerts/mutes`,()=>D.json({items:[]})),k.get(`/api/v1/subscriptions`,()=>D.json({items:[]})),k.get(`/api/v1/audit`,()=>D.json({items:[]})),k.get(`/api/v1/ip/checks`,()=>D.json({items:[]})))},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await V(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),G=H.story({beforeEach({msw:e}){e.use(k.get(`/api/v1/metrics/summary`,()=>D.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await V(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),K=H.story({globals:{locale:`ru`},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),q=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Add Node/i })).not.toBeInTheDocument();
    await expect(canvas.getByText('Cluster Throughput').closest('a')).toHaveAttribute('href', '/nodes');
    await expect(canvas.queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
  },
})`,...U.input.parameters?.docs?.source}}},W.input.parameters={...W.input.parameters,docs:{...W.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/metrics/summary', () =>
        HttpResponse.json({
          active_alerts_count: 0,
          active_subscriptions: 0,
          active_users: 0,
          total_subscriptions: 0,
          total_users: 0,
          nodes: [],
        }),
      ),
      http.get('/api/v1/nodes', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/gateways', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/alerts/events', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/alerts/mutes', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/subscriptions', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/audit', () => HttpResponse.json({ items: [] })),
      http.get('/api/v1/ip/checks', () => HttpResponse.json({ items: [] })),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'No nodes registered yet' })).toBeVisible();
    await expect(canvas.getAllByRole('button', { name: 'Add Node' })).toHaveLength(1);
    await expect(canvas.queryByRole('button', { name: /Run IP Checks/i })).not.toBeInTheDocument();
  },
})`,...W.input.parameters?.docs?.source}}},G.input.parameters={...G.input.parameters,docs:{...G.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/metrics/summary', () =>
        HttpResponse.json({ code: 'internal_error', error: 'Database read failed' }, { status: 500 }),
      ),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('OVERVIEW FETCH ERROR')).toBeVisible();
  },
})`,...G.input.parameters?.docs?.source}}},K.input.parameters={...K.input.parameters,docs:{...K.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Обзор кластера' })).toBeVisible();
    await expect(await canvas.findByTestId('fleet-node-row-1')).toBeVisible();
    await expect(canvas.queryByRole('button', { name: /Проверить IP/i })).not.toBeInTheDocument();
    await expect(canvas.queryByRole('button', { name: /Добавить узел/i })).not.toBeInTheDocument();
  },
})`,...K.input.parameters?.docs?.source}}}})))()}J();export{U as DefaultCluster,W as EmptyCluster,G as FetchError,K as RussianLocale,q as __namedExportsOrder};