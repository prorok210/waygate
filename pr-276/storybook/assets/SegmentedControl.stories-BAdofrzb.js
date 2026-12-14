import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DbHHL40y.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{et as s,u as c}from"./queryString-BaiS0D-u.js";function l(e){let[t,n]=(0,u.useState)(`1h`);return(0,d.jsx)(s,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange(t)}})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),u=a(),i(),c(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`1h`,label:`1h`},{value:`6h`,label:`6h`},{value:`24h`,label:`24h`},{value:`7d`,label:`7d`}],h=r.meta({title:`UI/SegmentedControl`,component:s,args:{value:`1h`,onValueChange:p(),options:m,"aria-label":`Telemetry range`}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`24h`});await t.click(n),await f(n).toHaveAttribute(`aria-checked`,`true`)}}),_=h.story({render:()=>(0,d.jsx)(l,{"aria-label":`Sniffing protocol`,value:`http`,onValueChange:p(),size:`sm`,options:[{value:`http`,label:`http`},{value:`tls`,label:`tls`},{value:`Auto`,label:`Auto`}]}),play:async({canvasElement:e})=>{let t=e.querySelector(`.waygate-pill-label-lower`);await f(t).not.toBeNull()}}),v=[`Default`,`MixedCaseAndLowercase`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <SegmentedControlDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const opt24h = canvas.getByRole('radio', { name: '24h' });
    await userEvent.click(opt24h);
    await expect(opt24h).toHaveAttribute('aria-checked', 'true');
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <SegmentedControlDemo
      aria-label="Sniffing protocol"
      value="http"
      onValueChange={fn()}
      size="sm"
      options={[
        { value: 'http', label: 'http' },
        { value: 'tls', label: 'tls' },
        { value: 'Auto', label: 'Auto' },
      ]}
    />
  ),
  play: async ({ canvasElement }) => {
    const httpRadio = canvasElement.querySelector('.waygate-pill-label-lower');
    await expect(httpRadio).not.toBeNull();
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as Default,_ as MixedCaseAndLowercase,v as __namedExportsOrder};