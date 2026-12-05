import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-Cw74-0eq.js";import{$ as a,c as o}from"./i18n-B8mwG6dH.js";var s,c,l,u,d,f;function p(){return(p=e((()=>{n(),i(),o(),t(),{fn:s}=__STORYBOOK_MODULE_TEST__,c=r.meta({title:`UI/KPICard`,component:a,args:{title:`Active Fleet Throughput`,valueInteger:`412`,valueSuffix:`Mbps`}}),l=c.story({args:{delta:{label:`+14% vs 24h avg`,tone:`ok`},breakdownRows:[{label:`Healthy nodes`,value:`2 / 3`,tone:`ok`},{label:`Degraded nodes`,value:`1`,tone:`warn`}],drillTo:`/nodes`,drillLabel:`Open nodes inventory`}}),u=c.story({args:{title:`Cluster CPU Utilization`,valueInteger:`44`,valueSuffix:`%`,inChart:!0,onSelectChart:s(),breakdownRows:[{label:`Peak node`,value:`exit-us-03 (84.6%)`,tone:`warn`}]}}),d=c.story({args:{title:`Active Nodes`,valueInteger:3,valueSuffix:`/ 4`,delta:{label:`75% online`,tone:`warn`},meter:{percent:75,tone:`warn`,live:!0},to:`/nodes`}}),f=[`Default`,`ActiveInChart`,`CompactWithoutBreakdown`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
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
    title: 'Active Nodes',
    valueInteger: 3,
    valueSuffix: '/ 4',
    delta: { label: '75% online', tone: 'warn' },
    meter: { percent: 75, tone: 'warn', live: true },
    to: '/nodes',
  },
})`,...d.input.parameters?.docs?.source}}}})))()}p();export{u as ActiveInChart,d as CompactWithoutBreakdown,l as Default,f as __namedExportsOrder};