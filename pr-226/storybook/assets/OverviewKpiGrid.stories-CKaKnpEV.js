import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DCKfncKC.js";import{n as a,t as o}from"./OverviewKpiGrid-DnowUIZh.js";var s,c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),a(),t(),{expect:s}=__STORYBOOK_MODULE_TEST__,c={totalNodes:4,enabledCount:4,disabledCount:0,onlineCount:3,degradedCount:1,unreachableCount:0,pendingCount:0,needsAttentionCount:1,reportingNodesCount:3,totalRxBps:4902e4,totalTxBps:5788e4,totalThroughput:{value:`855.2`,unit:`Mbps`,formatted:`855.2 Mbps`,numericMbps:855.2},attentionNodeNames:[`exit-us-03`]},l=r.meta({title:`Overview/OverviewKpiGrid`,component:o,args:{aggregates:c,traffic:{totalUsedBytes:0x21c0000000,activeUsedBytes:91268055040,inactiveUsedBytes:0xc80000000,totalCount:3,usedValue:`135`,usedUnit:`GiB`,usedFormatted:`135 GiB`,activeUsedFormatted:`85.0 GiB`,inactiveUsedFormatted:`50.0 GiB`},subscriptions:{total:3,active:2,limited:1,expiredOrDisabled:0,activeUsers:2,totalUsers:3},alerts:{unmutedFiringCount:1,critical:1,warning:0,resolvedCount:2}}}),u=l.story({play:async({canvas:e})=>{let t=e.getByText(`Cluster Throughput`).closest(`a`);await s(t).toHaveAttribute(`href`,`/nodes`),await s(e.getByText(`75% online`)).toBeVisible(),await s(e.getByText(`85.0 GiB`)).toBeVisible(),await s(e.getByText(`50.0 GiB`)).toBeVisible(),await s(e.queryByText(/Total Nodes/i)).not.toBeInTheDocument(),await s(e.queryByText(/Quota Pool/i)).not.toBeInTheDocument(),await s(e.queryByText(/Unlimited/i)).not.toBeInTheDocument()}}),d=l.story({args:{aggregates:{...c,onlineCount:4,degradedCount:0,needsAttentionCount:0,reportingNodesCount:4,attentionNodeNames:[]},traffic:{totalUsedBytes:0x21c00000000,activeUsedBytes:0x21c00000000,inactiveUsedBytes:0,totalCount:12,usedValue:`2.11`,usedUnit:`TiB`,usedFormatted:`2.11 TiB`,activeUsedFormatted:`2.11 TiB`,inactiveUsedFormatted:`0 B`},subscriptions:{total:12,active:12,limited:0,expiredOrDisabled:0,activeUsers:9,totalUsers:9},alerts:{unmutedFiringCount:0,critical:0,warning:0,resolvedCount:0}},play:async({canvas:e})=>{await s(e.getByText(`100% online`)).toBeVisible(),await s(e.getByText(`2.11`)).toBeVisible(),await s(e.queryByText(/Unlimited/i)).not.toBeInTheDocument(),await s(e.queryByText(/quota/i)).not.toBeInTheDocument()}}),f=l.story({args:{aggregates:{...c,totalNodes:0,enabledCount:0,disabledCount:0,onlineCount:0,degradedCount:0,needsAttentionCount:0,reportingNodesCount:0,totalRxBps:0,totalTxBps:0,totalThroughput:{value:`0.0`,unit:`Mbps`,formatted:`0.0 Mbps`,numericMbps:0},attentionNodeNames:[]},traffic:{totalUsedBytes:0,activeUsedBytes:0,inactiveUsedBytes:0,totalCount:0,usedValue:`0`,usedUnit:`B`,usedFormatted:`0 B`,activeUsedFormatted:`0 B`,inactiveUsedFormatted:`0 B`},subscriptions:{total:0,active:0,limited:0,expiredOrDisabled:0,activeUsers:0,totalUsers:0},alerts:{unmutedFiringCount:0,critical:0,warning:0,resolvedCount:0}},play:async({canvas:e})=>{await s(e.getByText(`0 nodes`)).toBeVisible()}}),p=l.story({args:{aggregates:{...c,totalNodes:4,enabledCount:3,disabledCount:1,onlineCount:0,degradedCount:1,unreachableCount:2,needsAttentionCount:3,reportingNodesCount:0,totalRxBps:0,totalTxBps:0,totalThroughput:{value:`0.0`,unit:`Mbps`,formatted:`0.0 Mbps`,numericMbps:0}},alerts:{unmutedFiringCount:4,critical:3,warning:1,resolvedCount:0}},play:async({canvas:e})=>{await s(e.getByText(`0% online`)).toBeVisible(),await s(e.getByText(`3 critical`)).toBeVisible()}}),m=l.story({globals:{locale:`ru`},play:async({canvas:e})=>{await s(e.getByText(`Общий трафик`)).toBeVisible(),await s(e.getByText(`Огранич. / неакт.`)).toBeVisible(),await s(e.getByText(`75% онлайн`)).toBeVisible(),await s(e.queryByText(/Безлимит/i)).not.toBeInTheDocument(),await s(e.queryByText(/Лимит квот/i)).not.toBeInTheDocument()}}),h=[`DefaultCluster`,`AllHealthyUnlimitedTraffic`,`EmptyCluster`,`CriticalOutage`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas }) => {
    const throughputLink = canvas.getByText('Cluster Throughput').closest('a');
    await expect(throughputLink).toHaveAttribute('href', '/nodes');
    await expect(canvas.getByText('75% online')).toBeVisible();
    await expect(canvas.getByText('85.0 GiB')).toBeVisible();
    await expect(canvas.getByText('50.0 GiB')).toBeVisible();
    await expect(canvas.queryByText(/Total Nodes/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Quota Pool/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      onlineCount: 4,
      degradedCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 4,
      attentionNodeNames: [],
    },
    traffic: {
      totalUsedBytes: 2_319_282_339_840,
      activeUsedBytes: 2_319_282_339_840,
      inactiveUsedBytes: 0,
      totalCount: 12,
      usedValue: '2.11',
      usedUnit: 'TiB',
      usedFormatted: '2.11 TiB',
      activeUsedFormatted: '2.11 TiB',
      inactiveUsedFormatted: '0 B',
    },
    subscriptions: {
      total: 12,
      active: 12,
      limited: 0,
      expiredOrDisabled: 0,
      activeUsers: 9,
      totalUsers: 9,
    },
    alerts: {
      unmutedFiringCount: 0,
      critical: 0,
      warning: 0,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('100% online')).toBeVisible();
    await expect(canvas.getByText('2.11')).toBeVisible();
    await expect(canvas.queryByText(/Unlimited/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/quota/i)).not.toBeInTheDocument();
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      totalNodes: 0,
      enabledCount: 0,
      disabledCount: 0,
      onlineCount: 0,
      degradedCount: 0,
      needsAttentionCount: 0,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0.0', unit: 'Mbps', formatted: '0.0 Mbps', numericMbps: 0 },
      attentionNodeNames: [],
    },
    traffic: {
      totalUsedBytes: 0,
      activeUsedBytes: 0,
      inactiveUsedBytes: 0,
      totalCount: 0,
      usedValue: '0',
      usedUnit: 'B',
      usedFormatted: '0 B',
      activeUsedFormatted: '0 B',
      inactiveUsedFormatted: '0 B',
    },
    subscriptions: {
      total: 0,
      active: 0,
      limited: 0,
      expiredOrDisabled: 0,
      activeUsers: 0,
      totalUsers: 0,
    },
    alerts: {
      unmutedFiringCount: 0,
      critical: 0,
      warning: 0,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('0 nodes')).toBeVisible();
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    aggregates: {
      ...defaultAggregates,
      totalNodes: 4,
      enabledCount: 3,
      disabledCount: 1,
      onlineCount: 0,
      degradedCount: 1,
      unreachableCount: 2,
      needsAttentionCount: 3,
      reportingNodesCount: 0,
      totalRxBps: 0,
      totalTxBps: 0,
      totalThroughput: { value: '0.0', unit: 'Mbps', formatted: '0.0 Mbps', numericMbps: 0 },
    },
    alerts: {
      unmutedFiringCount: 4,
      critical: 3,
      warning: 1,
      resolvedCount: 0,
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('0% online')).toBeVisible();
    await expect(canvas.getByText('3 critical')).toBeVisible();
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Общий трафик')).toBeVisible();
    await expect(canvas.getByText('Огранич. / неакт.')).toBeVisible();
    await expect(canvas.getByText('75% онлайн')).toBeVisible();
    await expect(canvas.queryByText(/Безлимит/i)).not.toBeInTheDocument();
    await expect(canvas.queryByText(/Лимит квот/i)).not.toBeInTheDocument();
  },
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{d as AllHealthyUnlimitedTraffic,p as CriticalOutage,u as DefaultCluster,f as EmptyCluster,m as RussianLocale,h as __namedExportsOrder};