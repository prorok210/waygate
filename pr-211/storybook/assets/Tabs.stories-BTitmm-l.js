import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DLgyHq4X.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{c as s,x as c}from"./i18n-B8mwG6dH.js";function l(e){let[t,n]=(0,u.useState)(`events`);return(0,d.jsx)(c,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange?.(t)}})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),u=a(),i(),s(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`events`,label:`Events`,badge:1,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Firing and resolved alert events.`})},{value:`rules`,label:`Rules`,badge:8,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Threshold evaluation rules.`})},{value:`mutes`,label:`Mutes`,badge:1,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Active alert silences.`})}],h=r.meta({title:`UI/Tabs`,component:c,args:{items:m,"aria-label":`Alerts sections`,onValueChange:p()}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`tab`,{name:/Rules/});await t.click(n),await f(n).toHaveAttribute(`aria-selected`,`true`)}}),_=h.story({args:{variant:`underline`,defaultValue:`rules`}}),v=[`Pill`,`Underline`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <TabsDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const rulesTab = canvas.getByRole('tab', { name: /Rules/ });
    await userEvent.click(rulesTab);
    await expect(rulesTab).toHaveAttribute('aria-selected', 'true');
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'underline',
    defaultValue: 'rules',
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as Pill,_ as Underline,v as __namedExportsOrder};