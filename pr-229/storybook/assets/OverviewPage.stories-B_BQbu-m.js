import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{St as r,a as i,ft as a,i as o,n as s,pt as c,t as l,xt as u}from"./preview-BZ09-1jd.js";import{t as d}from"./jsx-runtime-DclU3Yl9.js";import{i as f,n as p,s as m,t as h}from"./overview-mnvbCO6M.js";import{At as g,D as _,K as v,Mt as y,Pn as b,Pt as x,Qn as S,W as C,bt as w,c as T,rn as E,t as D}from"./i18n-C1BYbYxW.js";import{i as O,r as k}from"./is-common-asset-request-Bln-NyXz.js";import{i as A,s as j}from"./chains-B2-4pqv8.js";import{t as M}from"./FleetHealthCard-BulumLpw.js";import{t as N}from"./IPHealthCard-B5N3bJBK.js";import{t as P}from"./LiveFleetList-C4j-i_8c.js";import{t as F}from"./OverviewKpiGrid-JRa-1Q-E.js";import{t as I}from"./OverviewTelemetryCard-DT1cEvt6.js";function L({onAddNode:e}){let t=r(),{t:n}=S(),i=m();return(0,R.jsxs)(`div`,{className:`flex flex-col gap-5`,children:[(0,R.jsx)(_,{title:n(`overview.title`),freshness:n(`overview.updatedAt`,{time:C(i.freshTs,!0),sse:i.sseStatusLabel})}),i.overviewError?(0,R.jsx)(y,{severity:`error`,code:n(`overview.fetchErrorCode`),message:i.overviewError,action:{label:n(`overview.retry`),onClick:i.refetchOverview}}):null,i.isInitialLoading?(0,R.jsxs)(`div`,{"data-testid":`overview-skeleton`,className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(`div`,{className:`col-span-1 grid grid-cols-1 gap-4 sm:grid-cols-2 md:col-span-8 lg:grid-cols-6 xl:col-span-12 xl:grid-cols-5`,children:[`lg:col-span-3 xl:col-span-1`,`lg:col-span-3 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`lg:col-span-2 xl:col-span-1`,`sm:col-span-2 lg:col-span-2 xl:col-span-1`].map((e,t)=>(0,R.jsx)(g,{variant:`card`,className:e},t))}),(0,R.jsx)(g,{variant:`chart`,className:`col-span-1 md:col-span-8 xl:col-span-8`}),(0,R.jsx)(g,{variant:`chart`,className:`col-span-1 md:col-span-4 xl:col-span-4`}),[`xl:col-span-5`,`xl:col-span-4`,`xl:col-span-3`].map(e=>(0,R.jsx)(g,{variant:`row`,className:`col-span-1 h-44 md:col-span-4 ${e}`},e))]}):(0,R.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 md:grid-cols-8 xl:grid-cols-12`,children:[(0,R.jsx)(F,{aggregates:i.fleetAggregates,traffic:i.trafficSummary,subscriptions:i.subCounts,alerts:i.alertSummary}),i.nodes.length===0?(0,R.jsx)(w,{className:`col-span-1 md:col-span-8 xl:col-span-12`,icon:(0,R.jsx)(b,{size:20}),headingLevel:`h2`,title:n(`overview.emptyClusterTitle`),description:n(`overview.emptyClusterDesc`),primaryAction:{label:n(`overview.addNodeCta`),leftIcon:(0,R.jsx)(E,{size:14}),onClick:()=>e?e():void t({to:`/nodes`,search:{action:`new`}})},secondaryAction:{label:n(`overview.configureProviders`),onClick:()=>void t({to:`/providers`})}}):null,(0,R.jsx)(I,{className:`col-span-1 md:col-span-8 xl:col-span-8`,nodes:i.nodes,selectedTarget:i.effectiveTarget,onSelectTarget:i.setSelectedTarget,activeMetric:i.activeMetric,onMetricChange:i.setActiveMetric,range:i.range,onRangeChange:i.setRange,series:i.chartSeries,labels:i.chartLabels,tabs:i.chartTabs,loading:i.timeseriesLoading,error:i.timeseriesError,onRetry:i.refetchTimeseries}),(0,R.jsx)(M,{className:`col-span-1 md:col-span-4 xl:col-span-4`,aggregates:i.fleetAggregates,gatewaysCount:i.gateways.length,unmutedFiringAlerts:i.alertSummary.unmutedFiringCount}),(0,R.jsx)(P,{className:`col-span-1 md:col-span-8 xl:col-span-5`,rows:i.visibleFleetRows,totalNodesCount:i.nodes.length,enabledNodesCount:i.fleetAggregates.enabledCount,scope:i.fleetScope,onScopeChange:i.setFleetScope,washedNodeIds:i.washedNodeIds,reducedMotion:i.reducedMotion,busyActions:i.nodeBusyActions,rowErrors:i.nodeRowErrors,onSyncNode:i.syncNode,onRequestRestart:i.setRestartTarget}),(0,R.jsx)(f,{className:`col-span-1 md:col-span-4 xl:col-span-4`,firingEvents:i.alertSummary.firing,resolvedEvents:i.alertSummary.resolved,activeMutes:i.activeMutes,mutedAlertIds:i.mutedAlertIds,mutingAlertId:i.mutingAlertId,washedAlertIds:i.washedAlertIds,reducedMotion:i.reducedMotion,totalNodesCount:i.nodes.length,needsAttentionCount:i.fleetAggregates.needsAttentionCount,unmutedFiringCount:i.alertSummary.unmutedFiringCount,onMuteAlert1h:i.muteAlert1h}),(0,R.jsx)(p,{className:`col-span-1 md:col-span-4 xl:col-span-3`,entries:i.recentAudit,loading:i.auditLoading,error:i.auditError,onRetry:i.refetchAudit}),(0,R.jsx)(N,{className:`col-span-1 md:col-span-8 xl:col-span-12`,summary:i.ipSummary,loading:i.ipLoading})]}),(0,R.jsx)(x,{open:i.restartTarget!==null,onOpenChange:e=>!e&&!i.restarting&&i.setRestartTarget(null),variant:`destructive`,title:i.restartTarget?n(`overview.restartTitle`,{name:i.restartTarget.name}):n(`overview.restartTitleFallback`),description:n(`overview.restartDescription`),confirmLabel:n(`overview.restartConfirm`),loading:i.restarting,onConfirm:i.confirmRestartNode})]})}var R;function z(){return(z=e((()=>{u(),v(),T(),D(),h(),R=d()})))()}var B,V,H,U,W,G,K,q;function J(){return(J=e((()=>{n(),c(),O(),l(),i(),A(),z(),B=d(),t(),{expect:V}=__STORYBOOK_MODULE_TEST__,H=s.meta({title:`Pages/OverviewPage`,component:L,parameters:{layout:`padded`},decorators:[e=>(0,B.jsx)(j,{enabled:!1,children:(0,B.jsx)(e,{})})],beforeEach({msw:e}){e.use(...o)}}),U=H.story({play:async({canvas:e})=>{await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Add Node/i})).not.toBeInTheDocument(),await V(e.getByText(`Cluster Throughput`).closest(`a`)).toHaveAttribute(`href`,`/nodes`),await V(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await V(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),W=H.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({active_alerts_count:0,active_subscriptions:0,active_users:0,total_subscriptions:0,total_users:0,nodes:[]})),a.get(`/api/v1/nodes`,()=>k.json({items:[]})),a.get(`/api/v1/gateways`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/events`,()=>k.json({items:[]})),a.get(`/api/v1/alerts/mutes`,()=>k.json({items:[]})),a.get(`/api/v1/subscriptions`,()=>k.json({items:[]})),a.get(`/api/v1/audit`,()=>k.json({items:[]})),a.get(`/api/v1/ip/checks`,()=>k.json({items:[]})),a.get(`/api/v1/ip/rotations`,()=>k.json({items:[]})))},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`No nodes registered yet`})).toBeVisible(),await V(e.getAllByRole(`button`,{name:`Add Node`})).toHaveLength(1),await V(e.queryByRole(`button`,{name:/Run IP Checks/i})).not.toBeInTheDocument()}}),G=H.story({beforeEach({msw:e}){e.use(a.get(`/api/v1/metrics/summary`,()=>k.json({code:`internal_error`,error:`Database read failed`},{status:500})))},play:async({canvas:e})=>{await V(await e.findByText(`OVERVIEW FETCH ERROR`)).toBeVisible()}}),K=H.story({globals:{locale:`ru`},play:async({canvas:e})=>{await V(await e.findByRole(`heading`,{name:`Обзор кластера`})).toBeVisible(),await V(await e.findByTestId(`fleet-node-row-1`)).toBeVisible(),await V(e.queryByRole(`button`,{name:/Проверить IP/i})).not.toBeInTheDocument(),await V(e.queryByRole(`button`,{name:/Добавить узел/i})).not.toBeInTheDocument()}}),q=[`DefaultCluster`,`EmptyCluster`,`FetchError`,`RussianLocale`],U.input.parameters={...U.input.parameters,docs:{...U.input.parameters?.docs,source:{originalSource:`meta.story({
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