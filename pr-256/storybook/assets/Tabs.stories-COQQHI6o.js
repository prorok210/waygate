import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-B5fIQ1v6.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{C as s,u as c}from"./queryString-BWqIiREp.js";function l(e){let[t,n]=(0,u.useState)(`events`);return(0,d.jsx)(s,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange?.(t)}})}var u,d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),u=a(),i(),c(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`events`,label:`Events`,badge:1,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Firing and resolved alert events.`})},{value:`rules`,label:`Rules`,badge:8,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Threshold evaluation rules.`})},{value:`mutes`,label:`Mutes`,badge:1,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Active alert silences.`})}],h=r.meta({title:`UI/Tabs`,component:s,args:{items:m,"aria-label":`Alerts sections`,onValueChange:p()}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`tab`,{name:/Rules/});await t.click(n),await f(n).toHaveAttribute(`aria-selected`,`true`)}}),_=h.story({args:{variant:`underline`,defaultValue:`rules`}}),v=h.story({globals:{locale:`ru`},render:()=>(0,d.jsx)(l,{"aria-label":`Режимы конфигурации`,value:`xhttp`,onValueChange:p(),items:[{value:`xhttp`,label:`xhttp`,badge:2,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Транспорт xhttp`})},{value:`events`,label:`События`,badge:1,content:(0,d.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`События тревог`})}]})}),y=[`Pill`,`Underline`,`PillWithLowercaseAndRussian`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <TabsDemo
      aria-label="Режимы конфигурации"
      value="xhttp"
      onValueChange={fn()}
      items={[
        {
          value: 'xhttp',
          label: 'xhttp',
          badge: 2,
          content: <p className="type-body text-fg-secondary">Транспорт xhttp</p>,
        },
        {
          value: 'events',
          label: 'События',
          badge: 1,
          content: <p className="type-body text-fg-secondary">События тревог</p>,
        },
      ]}
    />
  ),
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{g as Pill,v as PillWithLowercaseAndRussian,_ as Underline,y as __namedExportsOrder};