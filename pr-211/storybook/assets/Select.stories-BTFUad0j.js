import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{Bt as t,Co as n,Mo as r,R as i,jo as a,n as o,po as s,r as c}from"./iframe-BSG-BJGU.js";function l(e){let[n,r]=(0,u.useState)(`all`);return(0,d.jsx)(`div`,{className:`max-w-xs`,children:(0,d.jsx)(t,{...e,value:n,onValueChange:t=>{r(t),e.onValueChange?.(t)}})})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{a(),u=n(),o(),i(),d=s(),r(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`all`,label:`All Nodes (Cluster · 3)`},{value:`1`,label:`core-de-02 (xray)`},{value:`2`,label:`edge-eu-01 (haproxy)`},{value:`3`,label:`exit-us-03 (xray)`}],h=c.meta({title:`UI/Select`,component:t,args:{ariaLabel:`Select telemetry target`,options:m,value:`all`,onValueChange:p()}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e})=>{await f(e.getByRole(`combobox`,{name:`Select telemetry target`})).toBeVisible()}}),_=h.story({args:{size:`sm`,hasError:!0,placeholder:`Choose transport`,value:``,options:[{value:`xhttp`,label:`XHTTP`},{value:`vision`,label:`XTLS Vision`}]}}),v=[`Default`,`SmallWithError`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <SelectDemo {...args} />,
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('combobox', { name: 'Select telemetry target' })).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    size: 'sm',
    hasError: true,
    placeholder: 'Choose transport',
    value: '',
    options: [
      { value: 'xhttp', label: 'XHTTP' },
      { value: 'vision', label: 'XTLS Vision' },
    ],
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as Default,_ as SmallWithError,v as __namedExportsOrder};