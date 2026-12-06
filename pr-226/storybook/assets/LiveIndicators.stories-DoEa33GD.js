import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-DCKfncKC.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{ct as i,u as a,ut as o}from"./queryString-BMJOhCCi.js";var s,c,l,u,d;function f(){return(f=e((()=>{n(),a(),s=r(),c=t.meta({title:`UI/LiveIndicators`,component:o}),l=[{tone:`ok`,label:`Healthy (live)`,live:!0},{tone:`info`,label:`CPU / Throughput (live)`,live:!0},{tone:`purple`,label:`Memory / Subs (live)`,live:!0},{tone:`warn`,label:`Degraded (live)`,live:!0},{tone:`crit`,label:`Offline / Critical`,live:!1},{tone:`accent`,label:`Control Accent`,live:!1},{tone:`muted`,label:`Disabled`,live:!1}],u=c.story({render:()=>(0,s.jsxs)(`div`,{className:`flex max-w-lg flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5`,children:[(0,s.jsx)(`div`,{className:`flex flex-wrap items-center gap-4`,children:l.map(e=>(0,s.jsxs)(`div`,{className:`inline-flex items-center gap-2 text-[0.8125rem] text-fg-secondary`,children:[(0,s.jsx)(o,{tone:e.tone,live:e.live}),(0,s.jsx)(`span`,{children:e.label})]},e.tone))}),(0,s.jsxs)(`div`,{className:`grid grid-cols-1 gap-3 sm:grid-cols-3`,children:[(0,s.jsx)(i,{label:`CPU`,valueText:`24.5%`,secondaryText:`L 0.42`,percent:24.5,tone:`info`,autoEscalate:!0,live:!0}),(0,s.jsx)(i,{label:`RAM`,valueText:`52.0%`,secondaryText:`1.0 / 2.0 GiB`,percent:52,tone:`purple`,autoEscalate:!0,live:!0}),(0,s.jsx)(i,{label:`Disk`,valueText:`81.2%`,percent:81.2,tone:`ok`,autoEscalate:!0,live:!0})]})]})}),d=[`DotsAndLiveBars`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-lg flex-col gap-5 rounded-lg border border-line-hairline bg-surface p-5">
      <div className="flex flex-wrap items-center gap-4">
        {DOT_TONES.map((item) => (
          <div key={item.tone} className="inline-flex items-center gap-2 text-[0.8125rem] text-fg-secondary">
            <LiveDot tone={item.tone} live={item.live} />
            <span>{item.label}</span>
          </div>
        ))}
      </div>

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <LiveMeterBar
          label="CPU"
          valueText="24.5%"
          secondaryText="L 0.42"
          percent={24.5}
          tone="info"
          autoEscalate
          live
        />
        <LiveMeterBar
          label="RAM"
          valueText="52.0%"
          secondaryText="1.0 / 2.0 GiB"
          percent={52}
          tone="purple"
          autoEscalate
          live
        />
        <LiveMeterBar label="Disk" valueText="81.2%" percent={81.2} tone="ok" autoEscalate live />
      </div>
    </div>
  ),
})`,...u.input.parameters?.docs?.source}}}})))()}f();export{u as DotsAndLiveBars,d as __namedExportsOrder};