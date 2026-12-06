import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DhfAGrUr.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{j as o,u as s}from"./queryString-BWXPw493.js";var c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),s(),c=a(),t(),{expect:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`UI/StatusBadge`,component:o,args:{variant:`up`}}),d=[`up`,`degraded`,`unreachable`,`disabled`,`in_sync`,`drifted`,`active`,`limited`,`critical`,`warning`,`verifying`,`xray`,`haproxy`],f=u.story({render:()=>(0,c.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:d.map(e=>(0,c.jsx)(o,{variant:e},e))})}),p=u.story({render:()=>(0,c.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,c.jsx)(o,{variant:`xray`,size:`sm`}),(0,c.jsx)(o,{variant:`haproxy`,size:`sm`}),(0,c.jsx)(o,{variant:`info`,label:`gateway`,size:`sm`}),(0,c.jsx)(o,{variant:`up`,label:`template`,size:`sm`}),(0,c.jsx)(o,{variant:`up`,size:`sm`}),(0,c.jsx)(o,{variant:`degraded`,size:`sm`}),(0,c.jsx)(o,{variant:`disabled`,size:`sm`})]}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await l(t.length).toBe(7);for(let e of t)await l(getComputedStyle(e).lineHeight).toBe(`12px`)}}),m=u.story({render:()=>(0,c.jsxs)(`div`,{className:`flex max-w-[260px] flex-wrap items-center gap-2`,children:[(0,c.jsx)(o,{variant:`up`,label:`Включена`}),(0,c.jsx)(o,{variant:`disabled`,label:`Отключена`}),(0,c.jsx)(o,{variant:`degraded`,label:`xhttp · vision`}),(0,c.jsx)(o,{variant:`critical`,label:`Very Long Diagnostic Badge Status Text Without Wrapping`})]})}),h=u.story({globals:{locale:`ru`},render:()=>(0,c.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:d.map(e=>(0,c.jsx)(o,{variant:e},e))})}),g=[`AllStates`,`CompactAndLowercaseCores`,`EdgeCasesAndLongLabels`,`RussianLocale`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge variant="xray" size="sm" />
      <StatusBadge variant="haproxy" size="sm" />
      <StatusBadge variant="info" label="gateway" size="sm" />
      <StatusBadge variant="up" label="template" size="sm" />
      <StatusBadge variant="up" size="sm" />
      <StatusBadge variant="degraded" size="sm" />
      <StatusBadge variant="disabled" size="sm" />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(7);
    for (const badge of badges) {
      await expect(getComputedStyle(badge).lineHeight).toBe('12px');
    }
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-[260px] flex-wrap items-center gap-2">
      <StatusBadge variant="up" label="Включена" />
      <StatusBadge variant="disabled" label="Отключена" />
      <StatusBadge variant="degraded" label="xhttp · vision" />
      <StatusBadge variant="critical" label="Very Long Diagnostic Badge Status Text Without Wrapping" />
    </div>
  ),
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{f as AllStates,p as CompactAndLowercaseCores,m as EdgeCasesAndLongLabels,h as RussianLocale,g as __namedExportsOrder};