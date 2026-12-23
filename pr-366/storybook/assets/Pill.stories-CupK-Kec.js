import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DTICpJ78.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{Ot as o}from"./ui-DSdrHE7N.js";import{A as s,Co as c,Do as l,Mo as u,O as d,To as f,k as p}from"./i18n-b80xxGYz.js";var m,h,g,_,v,y;function b(){return(b=e((()=>{n(),i(),o(),s(),m=a(),t(),{expect:h}=__STORYBOOK_MODULE_TEST__,g=r.meta({title:`UI/Pill`,component:d,args:{size:`sm`,children:`xray`}}),_=g.story({render:()=>(0,m.jsxs)(`div`,{className:`flex flex-col gap-4`,children:[(0,m.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,m.jsx)(d,{size:`xs`,className:`border-line-hairline bg-input text-fg-secondary`,children:`12`}),(0,m.jsx)(d,{size:`sm`,icon:(0,m.jsx)(f,{size:14}),className:`border-series-teal/35 bg-surface text-series-teal`,children:`xray`}),(0,m.jsx)(d,{size:`sm`,icon:(0,m.jsx)(c,{size:14}),className:`border-series-orchid/35 bg-surface text-series-orchid`,children:`haproxy`}),(0,m.jsx)(d,{size:`sm`,icon:(0,m.jsx)(l,{size:14}),className:`border-accent-signal/35 bg-violet-tint text-accent-signal`,children:`gateway`}),(0,m.jsx)(d,{size:`md`,icon:(0,m.jsx)(u,{size:14}),className:`border-ok/35 bg-ok-tint text-ok`,children:`VLESS REALITY`})]}),(0,m.jsx)(`div`,{className:`flex max-w-44 items-center gap-2 rounded-md border border-line-hairline bg-surface p-2`,children:(0,m.jsx)(d,{size:`sm`,truncate:!0,className:`border-line-rim bg-input text-fg`,children:`very-long-node-hostname-that-truncates.example.com`})}),(0,m.jsxs)(`div`,{className:`flex items-center gap-2`,children:[(0,m.jsx)(`span`,{className:`waygate-pill inline-flex h-6 items-center rounded-sm border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg`,children:(0,m.jsx)(p,{children:`http`})}),(0,m.jsx)(`span`,{className:`waygate-pill inline-flex h-6 items-center rounded-sm border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg`,children:(0,m.jsx)(p,{children:`Mixed Case 443`})})]})]}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await h(t.length).toBeGreaterThanOrEqual(6),await h(e.querySelector(`.waygate-pill-label-lower`)).not.toBeNull(),await h(e.querySelector(`.waygate-pill-label`)).not.toBeNull()}}),v=g.story({globals:{locale:`ru`},render:()=>(0,m.jsxs)(`div`,{className:`flex flex-wrap items-center gap-2`,children:[(0,m.jsx)(d,{size:`sm`,icon:(0,m.jsx)(u,{size:14}),className:`border-ok/35 bg-ok-tint text-ok`,children:`В сети`}),(0,m.jsx)(d,{size:`xs`,className:`border-line-hairline bg-input text-fg-secondary`,children:`по умолч.`}),(0,m.jsx)(d,{size:`md`,className:`border-accent-signal/35 bg-violet-tint text-accent-signal`,children:4})]})}),y=[`SizesAndTypography`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Pill size="xs" className="border-line-hairline bg-input text-fg-secondary">
          12
        </Pill>
        <Pill
          size="sm"
          icon={<CoreXray size={14} />}
          className="border-series-teal/35 bg-surface text-series-teal"
        >
          xray
        </Pill>
        <Pill
          size="sm"
          icon={<CoreHaproxy size={14} />}
          className="border-series-orchid/35 bg-surface text-series-orchid"
        >
          haproxy
        </Pill>
        <Pill
          size="sm"
          icon={<GatewayHex size={14} />}
          className="border-accent-signal/35 bg-violet-tint text-accent-signal"
        >
          gateway
        </Pill>
        <Pill size="md" icon={<StatusOk size={14} />} className="border-ok/35 bg-ok-tint text-ok">
          VLESS REALITY
        </Pill>
      </div>
      <div className="flex max-w-44 items-center gap-2 rounded-md border border-line-hairline bg-surface p-2">
        <Pill size="sm" truncate className="border-line-rim bg-input text-fg">
          very-long-node-hostname-that-truncates.example.com
        </Pill>
      </div>
      <div className="flex items-center gap-2">
        <span className="waygate-pill inline-flex h-6 items-center rounded-sm border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg">
          <PillLabel>http</PillLabel>
        </span>
        <span className="waygate-pill inline-flex h-6 items-center rounded-sm border border-line-hairline bg-input px-2.5 text-[0.75rem] leading-none text-fg">
          <PillLabel>Mixed Case 443</PillLabel>
        </span>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills.length).toBeGreaterThanOrEqual(6);
    await expect(canvasElement.querySelector('.waygate-pill-label-lower')).not.toBeNull();
    await expect(canvasElement.querySelector('.waygate-pill-label')).not.toBeNull();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-2">
      <Pill size="sm" icon={<StatusOk size={14} />} className="border-ok/35 bg-ok-tint text-ok">
        В сети
      </Pill>
      <Pill size="xs" className="border-line-hairline bg-input text-fg-secondary">
        по умолч.
      </Pill>
      <Pill size="md" className="border-accent-signal/35 bg-violet-tint text-accent-signal">
        {4}
      </Pill>
    </div>
  ),
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{v as RussianLocale,_ as SizesAndTypography,y as __namedExportsOrder};