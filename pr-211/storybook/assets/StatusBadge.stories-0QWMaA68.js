import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{R as t,it as n,n as r,po as i,r as a}from"./iframe-BSG-BJGU.js";var o,s,c,l,u,d;function f(){return(f=e((()=>{r(),t(),o=i(),s=a.meta({title:`UI/StatusBadge`,component:n,args:{variant:`up`}}),c=[`up`,`degraded`,`unreachable`,`disabled`,`in_sync`,`drifted`,`active`,`limited`,`critical`,`warning`,`verifying`,`xray`,`haproxy`],l=s.story({render:()=>(0,o.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:c.map(e=>(0,o.jsx)(n,{variant:e},e))})}),u=s.story({render:()=>(0,o.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,o.jsx)(n,{variant:`xray`,size:`sm`}),(0,o.jsx)(n,{variant:`haproxy`,size:`sm`}),(0,o.jsx)(n,{variant:`up`,size:`sm`}),(0,o.jsx)(n,{variant:`degraded`,size:`sm`})]})}),d=[`AllStates`,`Compact`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
})`,...l.input.parameters?.docs?.source}}},u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge variant="xray" size="sm" />
      <StatusBadge variant="haproxy" size="sm" />
      <StatusBadge variant="up" size="sm" />
      <StatusBadge variant="degraded" size="sm" />
    </div>
  ),
})`,...u.input.parameters?.docs?.source}}}})))()}f();export{l as AllStates,u as Compact,d as __namedExportsOrder};