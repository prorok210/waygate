import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-Dm--QUn8.js";import{$ as a,u as o}from"./queryString-Brek4T1z.js";var s,c,l,u,d,f,p,m;function h(){return(h=e((()=>{n(),i(),o(),t(),{expect:s,fn:c,userEvent:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`UI/RingGauge`,component:a,args:{centerValue:3,centerLabel:`Nodes`,slices:[{id:`up`,label:`Healthy`,value:2,color:`ok`},{id:`degraded`,label:`Degraded`,value:1,color:`warn`}]}}),d=u.story({}),f=u.story({args:{centerValue:`39`,centerLabel:`Sessions`,slices:[{id:`xray`,label:`Xray VLESS`,value:17,color:`teal`},{id:`haproxy`,label:`HAProxy L4`,value:22,color:`orchid`}]}}),p=u.story({args:{onSliceClick:c()},play:async({args:e,canvas:t})=>{let n=t.getByRole(`button`,{name:/Healthy/i});await l.click(n),await s(e.onSliceClick).toHaveBeenCalledWith(s.objectContaining({id:`up`,label:`Healthy`,value:2,color:`ok`}))}}),m=[`FleetHealth`,`MultiCoreSplit`,`InteractiveSliceClick`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    centerValue: '39',
    centerLabel: 'Sessions',
    slices: [
      { id: 'xray', label: 'Xray VLESS', value: 17, color: 'teal' },
      { id: 'haproxy', label: 'HAProxy L4', value: 22, color: 'orchid' },
    ],
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{d as FleetHealth,p as InteractiveSliceClick,f as MultiCoreSplit,m as __namedExportsOrder};