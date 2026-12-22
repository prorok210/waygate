import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CoHScTNx.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{t as s}from"./ui-DHcHI0_W.js";import{_ as c}from"./i18n-CyErUDOi.js";function l(e){let[t,n]=(0,u.useState)(e.value);return(0,d.jsx)(c,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange(t)}})}var u,d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),u=a(),i(),s(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`1h`,label:`1h`},{value:`6h`,label:`6h`},{value:`24h`,label:`24h`},{value:`7d`,label:`7d`}],h=r.meta({title:`UI/SegmentedControl`,component:c,args:{value:`1h`,onValueChange:p(),options:m,"aria-label":`Telemetry range`}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`24h`});await t.click(n),await f(n).toHaveAttribute(`aria-checked`,`true`)}}),_=h.story({render:()=>(0,d.jsx)(l,{"aria-label":`Sniffing protocol`,value:`http`,onValueChange:p(),size:`sm`,options:[{value:`http`,label:`http`},{value:`tls`,label:`tls`},{value:`Auto`,label:`Auto`}]}),play:async({canvasElement:e})=>{let t=e.querySelector(`.waygate-pill-label-lower`);await f(t).not.toBeNull()}}),v=h.story({render:()=>(0,d.jsx)(`div`,{className:`border-b border-line-divider`,children:(0,d.jsx)(l,{variant:`underline`,"aria-label":`Configuration mode`,value:`managed`,onValueChange:p(),options:[{value:`managed`,label:`Builder`},{value:`raw`,label:`Raw`}]})}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`Raw`});await t.click(n),await f(n).toHaveAttribute(`aria-checked`,`true`)}}),y=[`Default`,`MixedCaseAndLowercase`,`Underline`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="border-b border-line-divider">
      <SegmentedControlDemo
        variant="underline"
        aria-label="Configuration mode"
        value="managed"
        onValueChange={fn()}
        options={[
          { value: 'managed', label: 'Builder' },
          { value: 'raw', label: 'Raw' },
        ]}
      />
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    const rawRadio = canvas.getByRole('radio', { name: 'Raw' });
    await userEvent.click(rawRadio);
    await expect(rawRadio).toHaveAttribute('aria-checked', 'true');
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{g as Default,_ as MixedCaseAndLowercase,v as Underline,y as __namedExportsOrder};