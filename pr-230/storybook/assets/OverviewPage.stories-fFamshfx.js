import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{Bt as r,Mt as i,Vt as a,a as o,i as s,jt as c,n as l,t as u}from"./preview-BEnGyhGl.js";import{t as d}from"./jsx-runtime-DclU3Yl9.js";import{i as f,n as p,s as m,t as h}from"./overview-DWD4D_4y.js";import{In as g,It as _,J as v,K as y,Mt as b,Pt as x,St as S,an as C,er as w,k as T,r as E,u as D}from"./queryString-v1aUyMEj.js";import{i as O,r as k}from"./is-common-asset-request-Bln-NyXz.js";import{i as A,s as j}from"./chains-J8TOEvXz.js";import{t as M}from"./FleetHealthCard-DoS5BH75.js";import{t as N}from"./IPHealthCard-DS6TgstF.js";import{t as P}from"./LiveFleetList-CCFEILec.js";import{t as F}from"./OverviewKpiGrid-CAxVZWjP.js";import{t as I}from"./OverviewTelemetryCard-DyZG1_Kz.js";function L({onAddNode:e}){let t=a(),{t:n}=w(),r=m();return(0,R.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,R.jsx)(T,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:y(r.freshTs,!0),sse:r.sseStatusLabel})}),r.overviewError?(0,R.jsx)(x,{severity:`error`,code:n(`overview.fetchErrorCode`),message:r.overviewError,action:{label:n(`overview.retry`),onClick:r.refetchOverview}}):null,r.isInitialLoading?(0,R.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:[`lg:col-span-3 xl:col-span-1`,`lg:col-span-3 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`sm:col-span-2 lg:col-span-2 xl:col-span-1`].map((e,t)=>(0,R.jsx)(b,{variant:`card`,className:e},t))}),(0,R.jsx)(b,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-8`}),(0,R.jsx)(b,{variant:`chart`,className:`col-span-1 md:col-span-4 xl:col-span-4`}),[`xl:col-span-5`,`xl:col-span-4`,`xl:col-span-3`].map(e=>(0,R.jsx)(b,{variant:`row`,className:`col-span-1 h-44 md:col-span-4 ${e}`},e))]}):(0,R.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(F,{aggregates:r.fleetAggregates,traffic:r.trafficSummary,subscriptions:r.subCounts,alerts:r.alertSummary}),r.nodes.length===0?(0,R.jsx)(S,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,R.jsx)(g,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:{label:n(`overview.addNodeCta`),leftIcon:(0,R.jsx)(C,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/providers`})}}):null,(0,R.jsx)(I,{className:`col-span-1 md:col-span-8 xl:col-span-8`,nodes:r.nodes,selectedTarget:r.effectiveTarget,onSelectTarget:r.setSelectedTarget,activeMetric:r.activeMetric,onMetricChange:r.setActiveMetric,range:r.range,onRangeChange:r.setRange,series:r.chartSeries,labels:r.chartLabels,tabs:r.chartTabs,loading:r.timeseriesLoading,error:r.timeseriesError,onRetry:r.refetchTimeseries}),(0,R.jsx)(M,{className:`col-span-1 md:col-span-4 xl:col-span-4`,aggregates:r.fleetAggregates,gatewaysCount:r.gateways.length,unmutedFiringAlerts:r.alertSummary.unmutedFiringCount}),(0,R.jsx)(P,{className:`col-span-1 md:col-span-8 xl:col-span-5`,rows:r.visibleFleetRows,totalNodesCount:r.nodes.length,enabledNodesCount:r.fleetAggregates.enabledCount,scope:r.fleetScope,onScopeChange:r.setFleetScope,washedNodeIds:r.washedNodeIds,reducedMotion:r.reducedMotion,busyActions:r.nodeBusyActions,rowErrors:r.nodeRowErrors,onSyncNode:r.syncNode,onRequestRestart:r.setRestartTarget}),(0,R.jsx)(f,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:r.alertSummary.firing,resolvedEvents:r.alertSummary.resolved,activeMutes:r.activeMutes,mutedAlertIds:r.mutedAlertIds,mutingAlertId:r.mutingAlertId,washedAlertIds:r.washedAlertIds,reducedMotion:r.reducedMotion,totalNodesCount:r.nodes.length,needsAttentionCount:r.fleetAggregates.needsAttentionCount,unmutedFiringCount:r.alertSummary.unmutedFiringCount,onMuteAlert1h:r.muteAlert1h}),(0,R.jsx)(p,{className:`col-span-1 md:col-span-4 xl:col-span-3`,entries:r.recentAudit,loading:r.auditLoading,error:r.auditError,onRetry:r.refetchAudit}),(0,R.jsx)(N,{className:`col-span-1 md:col-span-8 xl:col-span-12`,summary:r.ipSummary,loading:r.ipLoading})]}),(0,R.jsx)(_,{open:r.restartTarget!==null,onOpenChange:e=>!e&&!r.restarting&&r.setRestartTarget(null),variant:`destructive`,title:r.restartTarget?n(`overview.restartTitle`,{name:r.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:r.restarting,onConfirm:r.confirmRestartNode})]})}var R;function z(){return(z=e((()=>{r(),v(),D(),E(),h(),R=d()})))()}var B,V,H,U,W,G,K,q;function J(){return(J=e((()=>{n(),i(),O(),u(),o(),A(),z(),B=d(),t(),{expect:V}=__STORYBOOK_MODULE_TEST__,H=l.meta({title:`Pages/OverviewPage`,component:L,parameters:{layout:`padded`},decorators:[e=>(0,B.jsx)(j,{enabled:!1,children:(0,B.jsx)(e,{})})],beforeEach({msw:e}){e.use(...s)}}),U=H.story({play:async({canvas:e})=>{await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await V(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await V(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await V(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),W=H.story({beforeEach({msw:e}){e.use(c.get(`/api/v1/metrics/summary`,()=>k.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),c.get(`/api/v1/nodes`,()=>k.json({items:[]})),c.get(`/api/v1/gateways`,()=>k.json({items:[]})),c.get(`/api/v1/alerts/events`,()=>k.json({items:[]})),c.get(`/api/v1/alerts/mutes`,()=>k.json({items:[]})),c.get(`/api/v1/subscriptions`,()=>k.json({items:[]})),c.get(`/api/v1/audit`,()=>k.json({items:[]})),c.get(`/api/v1/ip/checks`,()=>k.json({items:[]})),c.get(`/api/v1/ip/rotations`,()=>k.json({items:[]})))},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await V(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),G=H.story({beforeEach({msw:e}){e.use(c.get(`/api/v1/metrics/summary`,()=>k.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await V(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),K=H.story({globals:{locale:`ru`},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),q=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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
      http.get('/api/v1/ip/rotations', () => HttpResponse.json({ items: [] })),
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