import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-BZ09-1jd.js";import{n as a,t as o}from"./FleetHealthCard-BulumLpw.js";var s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),a(),t(),{expect:s}=__STORYBOOK_MODULE_TEST__,c={totalNodes:4,enabledCount:4,disabledCount:0,onlineCount:2,degradedCount:1,unreachableCount:1,pendingCount:0,needsAttentionCount:2,reportingNodesCount:2,totalRxBps:487e5,totalTxBps:576e5,totalThroughput:{value:`850.4`,unit:`Mbps`,formatted:`850.4 Mbps`,numericMbps:850.4},attentionNodeNames:[`exit-us-03`,`relay-eu-02`]},l=r.meta({title:`Overview/FleetHealthCard`,component:o,args:{aggregates:c,gatewaysCount:2,unmutedFiringAlerts:1}}),u=l.story({play:async({canvas:e})=>{await s(e.getByText(`In Sync`)).toBeVisible(),await s(e.getByText(`Degraded`)).toBeVisible(),await s(e.getByText(`Unreachable`)).toBeVisible(),await s(e.queryByText(`Pending Poll`)).not.toBeInTheDocument(),await s(e.queryByText(`Disabled`)).not.toBeInTheDocument(),await s(e.queryByText(/Xray/i)).not.toBeInTheDocument(),await s(e.getByRole(`link`,{name:/External Gateways/i})).toBeVisible()}}),d=l.story({args:{aggregates:{...c,totalNodes:4,enabledCount:4,onlineCount:4,degradedCount:0,unreachableCount:0,pendingCount:0,needsAttentionCount:0,reportingNodesCount:4,attentionNodeNames:[]},gatewaysCount:1,unmutedFiringAlerts:0},play:async({canvas:e})=>{await s(e.getByText(`All monitored services operating normally`)).toBeVisible(),await s(e.getByText(`In Sync`)).toBeVisible(),await s(e.queryByText(`Degraded`)).not.toBeInTheDocument(),await s(e.queryByText(`Unreachable`)).not.toBeInTheDocument()}}),f=l.story({args:{aggregates:{...c,totalNodes:5,enabledCount:4,disabledCount:1,onlineCount:2,degradedCount:0,unreachableCount:1,pendingCount:1,needsAttentionCount:2},gatewaysCount:3,unmutedFiringAlerts:2},play:async({canvas:e})=>{await s(e.getByText(`Pending Poll`)).toBeVisible(),await s(e.getByText(`Disabled`)).toBeVisible(),await s(e.getByText(`3 separate`)).toBeVisible()}}),p=l.story({args:{aggregates:{totalNodes:0,enabledCount:0,disabledCount:0,onlineCount:0,degradedCount:0,unreachableCount:0,pendingCount:0,needsAttentionCount:0,reportingNodesCount:0,totalRxBps:0,totalTxBps:0,totalThroughput:{value:`0.0`,unit:`Mbps`,formatted:`0.0 Mbps`,numericMbps:0},attentionNodeNames:[]},gatewaysCount:0,unmutedFiringAlerts:0},play:async({canvas:e})=>{await s(e.getByText(`No nodes registered yet`)).toBeVisible(),await s(e.getByText(`0 separate`)).toBeVisible(),await s(e.queryByRole(`img`)).not.toBeInTheDocument()}}),m=l.story({globals:{locale:`ru`},play:async({canvas:e})=>{await s(e.getByText(`Распределение узлов`)).toBeVisible(),await s(e.getByText(`Синхронизированы`)).toBeVisible(),await s(e.getByText(`Внешние шлюзы`)).toBeVisible()}}),h=[`MixedHealthStates`,`AllInSync`,`WithPendingAndDisabledNodes`,`EmptyFleet`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText('In Sync')).toBeVisible();
    await expect(canvas.getByText('Degraded')).toBeVisible();
    await expect(canvas.getByText('Unreachable')).toBeVisible();
    await expect(canvas.queryByText('Pending Poll')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Disabled')).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Xray/i)).not.toBeInTheDocument();
    await expect(canvas.getByRole('link', { name: /External Gateways/i })).toBeVisible();
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      ...mixedAggregates,
      totalNodes: 4,
      enabledCount: 4,
      onlineCount: 4,
      degradedCount: 0,
      unreachableCount: 0,
      pendingCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 4,
      attentionNodeNames: [],
    },
    gatewaysCount: 1,
    unmutedFiringAlerts: 0,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('All monitored services operating normally')).toBeVisible();
    await expect(canvas.getByText('In Sync')).toBeVisible();
    await expect(canvas.queryByText('Degraded')).not.toBeInTheDocument();
    await expect(canvas.queryByText('Unreachable')).not.toBeInTheDocument();
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      ...mixedAggregates,
      totalNodes: 5,
      enabledCount: 4,
      disabledCount: 1,
      onlineCount: 2,
      degradedCount: 0,
      unreachableCount: 1,
      pendingCount: 1,
      needsAttentionCount: 2,
    },
    gatewaysCount: 3,
    unmutedFiringAlerts: 2,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Pending Poll')).toBeVisible();
    await expect(canvas.getByText('Disabled')).toBeVisible();
    await expect(canvas.getByText('3 separate')).toBeVisible();
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      totalNodes: 0,
      enabledCount: 0,
      disabledCount: 0,
      onlineCount: 0,
      degradedCount: 0,
      unreachableCount: 0,
      pendingCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0.0', unit: 'Mbps', formatted: '0.0 Mbps', numericMbps: 0 },
      attentionNodeNames: [],
    },
    gatewaysCount: 0,
    unmutedFiringAlerts: 0,
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('No nodes registered yet')).toBeVisible();
    await expect(canvas.getByText('0 separate')).toBeVisible();
    await expect(canvas.queryByRole('img')).not.toBeInTheDocument();
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Распределение узлов')).toBeVisible();
    await expect(canvas.getByText('Синхронизированы')).toBeVisible();
    await expect(canvas.getByText('Внешние шлюзы')).toBeVisible();
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{d as AllInSync,p as EmptyFleet,u as MixedHealthStates,m as RussianLocale,f as WithPendingAndDisabledNodes,h as __namedExportsOrder};