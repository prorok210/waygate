import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DmvAXaAv.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{t as o,v as s}from"./ui-2t80yHaC.js";import{bo as c,xo as l,yo as u}from"./i18n-iFzAwkb2.js";var d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),i(),o(),d=a(),t(),{expect:f}=__STORYBOOK_MODULE_TEST__,p=r.meta({title:`UI/StatusBadge`,component:s,args:{variant:`up`}}),m=[`up`,`degraded`,`unreachable`,`disabled`,`in_sync`,`drifted`,`active`,`limited`,`critical`,`warning`,`verifying`,`xray`,`haproxy`,`singbox`],h=p.story({render:()=>(0,d.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:m.map(e=>(0,d.jsx)(s,{variant:e},e))})}),g=p.story({render:()=>(0,d.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,d.jsx)(s,{variant:`xray`,size:`sm`}),(0,d.jsx)(s,{variant:`haproxy`,size:`sm`}),(0,d.jsx)(s,{variant:`singbox`,size:`sm`}),(0,d.jsx)(s,{variant:`info`,label:`gateway`,size:`sm`}),(0,d.jsx)(s,{variant:`up`,label:`template`,size:`sm`}),(0,d.jsx)(s,{variant:`up`,size:`sm`}),(0,d.jsx)(s,{variant:`degraded`,size:`sm`}),(0,d.jsx)(s,{variant:`disabled`,size:`sm`})]}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await f(t.length).toBe(8);for(let e of t)await f(getComputedStyle(e).lineHeight).toBe(`12px`)}}),_=p.story({render:()=>(0,d.jsxs)(`div`,{className:`flex max-w-[260px] flex-wrap items-center gap-2`,children:[(0,d.jsx)(s,{variant:`up`,label:`Включена`}),(0,d.jsx)(s,{variant:`disabled`,label:`Отключена`}),(0,d.jsx)(s,{variant:`degraded`,label:`xhttp · vision`}),(0,d.jsx)(s,{variant:`critical`,label:`Very Long Diagnostic Badge Status Text Without Wrapping`})]})}),v=p.story({render:()=>(0,d.jsxs)(`div`,{className:`flex items-center gap-4 text-fg`,children:[(0,d.jsx)(c,{size:12,title:`sing-box 12px`}),(0,d.jsx)(c,{size:16,title:`sing-box 16px`}),(0,d.jsx)(c,{size:20,title:`sing-box 20px`}),(0,d.jsx)(l,{size:16,title:`xray 16px`}),(0,d.jsx)(u,{size:16,title:`haproxy 16px`})]})}),y=p.story({globals:{locale:`ru`},render:()=>(0,d.jsx)(`div`,{className:`flex flex-wrap items-center gap-2`,children:m.map(e=>(0,d.jsx)(s,{variant:e},e))})}),b=[`AllStates`,`CompactAndLowercaseCores`,`EdgeCasesAndLongLabels`,`CoreIconSizes`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge variant="xray" size="sm" />
      <StatusBadge variant="haproxy" size="sm" />
      <StatusBadge variant="singbox" size="sm" />
      <StatusBadge variant="info" label="gateway" size="sm" />
      <StatusBadge variant="up" label="template" size="sm" />
      <StatusBadge variant="up" size="sm" />
      <StatusBadge variant="degraded" size="sm" />
      <StatusBadge variant="disabled" size="sm" />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const badges = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(badges.length).toBe(8);
    for (const badge of badges) {
      await expect(getComputedStyle(badge).lineHeight).toBe('12px');
    }
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-[260px] flex-wrap items-center gap-2">
      <StatusBadge variant="up" label="Включена" />
      <StatusBadge variant="disabled" label="Отключена" />
      <StatusBadge variant="degraded" label="xhttp · vision" />
      <StatusBadge variant="critical" label="Very Long Diagnostic Badge Status Text Without Wrapping" />
    </div>
  ),
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex items-center gap-4 text-fg">
      <CoreSingbox size={12} title="sing-box 12px" />
      <CoreSingbox size={16} title="sing-box 16px" />
      <CoreSingbox size={20} title="sing-box 20px" />
      <CoreXray size={16} title="xray 16px" />
      <CoreHaproxy size={16} title="haproxy 16px" />
    </div>
  ),
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      {SHOWCASE_VARIANTS.map((variant) => (
        <StatusBadge key={variant} variant={variant} />
      ))}
    </div>
  ),
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{h as AllStates,g as CompactAndLowercaseCores,v as CoreIconSizes,_ as EdgeCasesAndLongLabels,y as RussianLocale,b as __namedExportsOrder};