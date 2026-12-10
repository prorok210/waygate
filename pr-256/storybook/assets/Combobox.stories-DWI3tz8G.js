import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-8UrdgVvU.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{Rt as s,zt as c}from"./queryString-B9Nrr_k4.js";function l(e){let[t,n]=(0,u.useState)(e.value??``);return(0,d.jsx)(s,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange?.(t)}})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),u=a(),i(),c(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`100201`,label:`core-de-02-vm — 192.0.2.10`,description:`Bound to core-de-02 · fsn1 · cpx21 · running`,disabled:!0},{value:`100401`,label:`edge-fi-05-vm — 198.51.100.105`,description:`hel1 · cpx11 · running`,keywords:`hel1-dc2 100401`},{value:`100501`,label:`edge-nl-06-vm — 203.0.113.106`,description:`nbg1 · cx22 · running`,keywords:`nbg1-dc3 100501`}],h=r.meta({title:`UI/Combobox`,component:s,args:{id:`story-combobox`,ariaLabel:`Select server from provider`,placeholder:`Search or choose cloud VM...`,options:m,value:``,onValueChange:p()}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`combobox`,{name:`Select server from provider`});await t.click(n),await t.type(n,`hel1`);let r=await e.findByRole(`option`,{name:/edge-fi-05-vm/i});await t.click(r),await f(n).toHaveValue(`edge-fi-05-vm — 198.51.100.105`)}}),_=h.story({render:e=>(0,d.jsx)(l,{...e}),args:{value:`100401`}}),v=[`Default`,`WithSelectedValue`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  play: async ({ canvas, userEvent }) => {
    const input = canvas.getByRole('combobox', { name: 'Select server from provider' });
    await userEvent.click(input);
    await userEvent.type(input, 'hel1');
    const opt = await canvas.findByRole('option', { name: /edge-fi-05-vm/i });
    await userEvent.click(opt);
    await expect(input).toHaveValue('edge-fi-05-vm — 198.51.100.105');
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    value: '100401',
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as Default,_ as WithSelectedValue,v as __namedExportsOrder};