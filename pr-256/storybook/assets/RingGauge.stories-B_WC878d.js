import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B5fIQ1v6.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{tt as o,u as s}from"./queryString-BWqIiREp.js";var c,l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),s(),c=a(),t(),{expect:l,fn:u,userEvent:d}=__STORYBOOK_MODULE_TEST__,f=r.meta({title:`UI/RingGauge`,component:o,args:{centerValue:3,centerLabel:`Nodes`,slices:[{id:`up`,label:`Healthy`,value:2,color:`ok`},{id:`degraded`,label:`Degraded`,value:1,color:`warn`}]}}),p=f.story({}),m=f.story({args:{centerValue:`39`,centerLabel:`Sessions`,slices:[{id:`xray`,label:`Xray VLESS`,value:17,color:`teal`},{id:`haproxy`,label:`HAProxy L4`,value:22,color:`orchid`}]}}),h=f.story({args:{onSliceClick:u()},play:async({args:e,canvas:t})=>{let n=t.getByRole(`button`,{name:/Healthy/i});await d.click(n),await l(e.onSliceClick).toHaveBeenCalledWith(l.objectContaining({id:`up`,label:`Healthy`,value:2,color:`ok`}))}}),g=f.story({render:()=>(0,c.jsxs)(`div`,{className:`grid grid-cols-1 gap-4 sm:grid-cols-3`,children:[(0,c.jsx)(`div`,{className:`waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4`,children:(0,c.jsx)(o,{percent:42,centerValue:`42%`,centerLabel:`CPU`,subtitle:`4 cores · 1.24 load`,tone:`teal`,autoEscalate:!0,sizeVariant:`lg`})}),(0,c.jsx)(`div`,{className:`waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4`,children:(0,c.jsx)(o,{percent:78,centerValue:`78%`,centerLabel:`RAM`,subtitle:`12.5 / 16 GiB`,tone:`info`,autoEscalate:!0,sizeVariant:`lg`})}),(0,c.jsx)(`div`,{className:`waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4`,children:(0,c.jsx)(o,{percent:93,centerValue:`93%`,centerLabel:`Disk`,subtitle:`148 / 160 GiB`,tone:`teal`,autoEscalate:!0,sizeVariant:`lg`})})]}),play:async({canvas:e})=>{await l(e.getByText(`42%`)).toBeVisible(),await l(e.getByText(`78%`)).toBeVisible(),await l(e.getByText(`93%`)).toBeVisible()}}),_=[`FleetHealth`,`MultiCoreSplit`,`InteractiveSliceClick`,`InstrumentDialTrio`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    centerValue: '39',
    centerLabel: 'Sessions',
    slices: [
      { id: 'xray', label: 'Xray VLESS', value: 17, color: 'teal' },
      { id: 'haproxy', label: 'HAProxy L4', value: 22, color: 'orchid' },
    ],
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    onSliceClick: fn(),
  },
  play: async ({ args, canvas }) => {
    const healthyBtn = canvas.getByRole('button', { name: /Healthy/i });
    await userEvent.click(healthyBtn);
    await expect(args.onSliceClick).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'up', label: 'Healthy', value: 2, color: 'ok' }),
    );
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={42}
          centerValue="42%"
          centerLabel="CPU"
          subtitle="4 cores · 1.24 load"
          tone="teal"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={78}
          centerValue="78%"
          centerLabel="RAM"
          subtitle="12.5 / 16 GiB"
          tone="info"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
      <div className="waygate-card flex justify-center rounded-lg border border-line-hairline bg-surface p-4">
        <RingGauge
          percent={93}
          centerValue="93%"
          centerLabel="Disk"
          subtitle="148 / 160 GiB"
          tone="teal"
          autoEscalate
          sizeVariant="lg"
        />
      </div>
    </div>
  ),
  play: async ({ canvas }) => {
    await expect(canvas.getByText('42%')).toBeVisible();
    await expect(canvas.getByText('78%')).toBeVisible();
    await expect(canvas.getByText('93%')).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{p as FleetHealth,g as InstrumentDialTrio,h as InteractiveSliceClick,m as MultiCoreSplit,_ as __namedExportsOrder};