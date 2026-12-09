import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-BvolRjHP.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{N as i,u as a}from"./queryString-Bpx7qnpW.js";var o,s,c,l,u,d;function f(){return(f=e((()=>{n(),a(),o=r(),s=1024**3,c=t.meta({title:`UI/SegmentedQuotaBar`,component:i,args:{usedBytes:68*s,limitBytes:200*s,status:`active`,resetPeriod:`Resets monthly`}}),l=c.story({render:e=>(0,o.jsx)(`div`,{className:`max-w-xs`,children:(0,o.jsx)(i,{...e})})}),u=c.story({render:()=>(0,o.jsxs)(`div`,{className:`flex max-w-xs flex-col gap-4`,children:[(0,o.jsx)(i,{usedBytes:82*s,limitBytes:100*s,status:`active`,resetPeriod:`Monthly`}),(0,o.jsx)(i,{usedBytes:50*s,limitBytes:50*s,status:`limited`,resetPeriod:`Monthly`}),(0,o.jsx)(i,{usedBytes:17*s,limitBytes:0,status:`active`,unlimitedLabel:`Unlimited`})]})}),d=[`NormalUsage`,`WarningAndLimited`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="max-w-xs">
      <SegmentedQuotaBar {...args} />
    </div>
  ),
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-xs flex-col gap-4">
      <SegmentedQuotaBar usedBytes={82 * GIB} limitBytes={100 * GIB} status="active" resetPeriod="Monthly" />
      <SegmentedQuotaBar usedBytes={50 * GIB} limitBytes={50 * GIB} status="limited" resetPeriod="Monthly" />
      <SegmentedQuotaBar usedBytes={17 * GIB} limitBytes={0} status="active" unlimitedLabel="Unlimited" />
    </div>
  ),
})`,...u.input.parameters?.docs?.source}}}})))()}f();export{l as NormalUsage,u as WarningAndLimited,d as __namedExportsOrder};