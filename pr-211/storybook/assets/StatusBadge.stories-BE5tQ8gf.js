import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-Cw74-0eq.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{c as i,k as a}from"./i18n-B8mwG6dH.js";var o,s,c,l,u,d;function f(){return(f=e((()=>{n(),i(),o=r(),s=t.meta({title:`UI/StatusBadge`,component:a,args:{variant:`up`}}),c=[`up`,`degraded`,`unreachable`,`disabled`,`in_sync`,`drifted`,`active`,`limited`,`critical`,`warning`,`verifying`,`xray`,`haproxy`],l=s.story({render:()=>(0,o.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:c.map(e=>(0,o.jsx)(a,{variant:e},e))})}),u=s.story({render:()=>(0,o.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,o.jsx)(a,{variant:`xray`,size:`sm`}),(0,o.jsx)(a,{variant:`haproxy`,size:`sm`}),(0,o.jsx)(a,{variant:`up`,size:`sm`}),(0,o.jsx)(a,{variant:`degraded`,size:`sm`})]})}),d=[`AllStates`,`Compact`],l.input.parameters={...l.input.parameters,docs:{...l.input.parameters?.docs,source:{originalSource:`meta.story({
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