import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{Co as t,Mo as n,R as r,St as i,jo as a,n as o,po as s,r as c}from"./iframe-BSG-BJGU.js";function l(e){let[t,n]=(0,u.useState)(`1h`);return(0,d.jsx)(i,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange(t)}})}var u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{a(),u=t(),o(),r(),d=s(),n(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`1h`,label:`1h`},{value:`6h`,label:`6h`},{value:`24h`,label:`24h`},{value:`7d`,label:`7d`}],h=c.meta({title:`UI/SegmentedControl`,component:i,args:{value:`1h`,onValueChange:p(),options:m,"aria-label":`Telemetry range`}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`24h`});await t.click(n),await f(n).toHaveAttribute(`aria-checked`,`true`)}}),_=[`Default`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <SegmentedControlDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const opt24h = canvas.getByRole('radio', { name: '24h' });
    await userEvent.click(opt24h);
    await expect(opt24h).toHaveAttribute('aria-checked', 'true');
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{g as Default,_ as __namedExportsOrder};