import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DhfAGrUr.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{u as s,vt as c}from"./queryString-BWXPw493.js";function l(e){let[t,n]=(0,u.useState)(`all`);return(0,d.jsx)(`div`,{className:`max-w-xs`,children:(0,d.jsx)(c,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange?.(t)}})})}var u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),u=a(),i(),s(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`all`,label:`All Nodes (Cluster · 3)`},{value:`1`,label:`core-de-02 (xray)`},{value:`2`,label:`edge-eu-01 (haproxy)`},{value:`3`,label:`exit-us-03 (xray)`}],h=r.meta({title:`UI/Select`,component:c,args:{ariaLabel:`Select telemetry target`,options:m,value:`all`,onValueChange:p()}}),g=h.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e})=>{await f(e.getByRole(`combobox`,{name:`Select telemetry target`})).toBeVisible()}}),_=h.story({args:{size:`sm`,hasError:!0,placeholder:`Choose transport`,value:``,options:[{value:`xhttp`,label:`XHTTP`},{value:`vision`,label:`XTLS Vision`}]}}),v=[`Default`,`SmallWithError`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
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