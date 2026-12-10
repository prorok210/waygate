import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-btAWF-H-.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{A as s,k as c}from"./queryString-BWqIiREp.js";function l(e){let[t,n]=(0,u.useState)(e.checked);return(0,d.jsxs)(`div`,{className:`flex items-center gap-3`,children:[(0,d.jsx)(c,{...e,checked:t,onCheckedChange:t=>{n(t),e.onCheckedChange(t)}}),(0,d.jsx)(`span`,{className:`type-body text-fg`,children:t?`Enabled`:`Disabled`})]})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),u=a(),i(),s(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=r.meta({title:`UI/Switch`,component:c,args:{checked:!1,onCheckedChange:p(),"aria-label":`Cloudflare Proxied`}}),h=m.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`switch`,{name:`Cloudflare Proxied`});await f(n).toHaveAttribute(`aria-checked`,`false`),await t.click(n),await f(n).toHaveAttribute(`aria-checked`,`true`)}}),g=m.story({render:e=>(0,d.jsx)(l,{...e}),args:{checked:!0}}),_=m.story({args:{checked:!1,disabled:!0}}),v=[`Unchecked`,`Checked`,`Disabled`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveSwitch {...args} />,
  play: async ({ canvas, userEvent }) => {
    const toggle = canvas.getByRole('switch', { name: 'Cloudflare Proxied' });
    await expect(toggle).toHaveAttribute('aria-checked', 'false');
    await userEvent.click(toggle);
    await expect(toggle).toHaveAttribute('aria-checked', 'true');
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveSwitch {...args} />,
  args: {
    checked: true,
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    checked: false,
    disabled: true,
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as Checked,_ as Disabled,h as Unchecked,v as __namedExportsOrder};