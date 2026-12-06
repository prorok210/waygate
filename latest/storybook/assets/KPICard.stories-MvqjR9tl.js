import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-Cvq_-6Da.js";import{tt as a,u as o}from"./queryString-CN3F-V4q.js";var s,c,l,u,d,f,p;function m(){return(m=e((()=>{n(),i(),o(),t(),{fn:s}=__STORYBOOK_MODULE_TEST__,c=r.meta({title:`UI/KPICard`,component:a,args:{title:`Active Fleet Throughput`,valueInteger:`412`,valueSuffix:`Mbps`}}),l=c.story({args:{delta:{label:`+14% vs 24h avg`,tone:`ok`},breakdownRows:[{label:`Healthy nodes`,value:`2 / 3`,tone:`ok`},{label:`Degraded nodes`,value:`1`,tone:`warn`}],drillTo:`/nodes`,drillLabel:`Open nodes inventory`}}),u=c.story({args:{title:`Cluster CPU Utilization`,valueInteger:`44`,valueSuffix:`%`,inChart:!0,onSelectChart:s(),breakdownRows:[{label:`Peak node`,value:`exit-us-03 (84.6%)`,tone:`warn`}]}}),d=c.story({args:{title:`Active Subscriptions`,valueInteger:`2`,valueSuffix:`/ 3`,delta:{label:`67% active`,tone:`warn`},breakdownRows:[{label:`Limited`,value:`1`,tone:`warn`}]}}),f=c.story({args:{title:`Active Nodes`,valueInteger:3,valueSuffix:`/ 4`,delta:{label:`75% online`,tone:`warn`},meter:{percent:75,tone:`warn`,live:!0},to:`/nodes`}}),p=[`Default`,`ActiveInChart`,`LowercaseDeltaBadge`,`CompactWithoutBreakdown`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    delta: { label: '+14% vs 24h avg', tone: 'ok' },
    breakdownRows: [
      { label: 'Healthy nodes', value: '2 / 3', tone: 'ok' },
      { label: 'Degraded nodes', value: '1', tone: 'warn' },
    ],
    drillTo: '/nodes',
    drillLabel: 'Open nodes inventory',
  },
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Cluster CPU Utilization',
    valueInteger: '44',
    valueSuffix: '%',
    inChart: true,
    onSelectChart: fn(),
    breakdownRows: [{ label: 'Peak node', value: 'exit-us-03 (84.6%)', tone: 'warn' }],
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Active Subscriptions',
    valueInteger: '2',
    valueSuffix: '/ 3',
    delta: { label: '67% active', tone: 'warn' },
    breakdownRows: [{ label: 'Limited', value: '1', tone: 'warn' }],
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    title: 'Active Nodes',
    valueInteger: 3,
    valueSuffix: '/ 4',
    delta: { label: '75% online', tone: 'warn' },
    meter: { percent: 75, tone: 'warn', live: true },
    to: '/nodes',
  },
})`,...f.input.parameters?.docs?.source}}}})))()}m();export{u as ActiveInChart,f as CompactWithoutBreakdown,l as Default,d as LowercaseDeltaBadge,p as __namedExportsOrder};