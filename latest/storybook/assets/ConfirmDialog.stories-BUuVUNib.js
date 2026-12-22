import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BMQgQ0H0.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{_t as s,t as c}from"./ui-mwJZp-xy.js";import{Pi as l}from"./i18n-vevLXX9D.js";function u(e){let[t,n]=(0,d.useState)(!1);return(0,f.jsxs)(`div`,{children:[(0,f.jsx)(l,{variant:`danger`,onClick:()=>n(!0),children:`Trigger Delete`}),(0,f.jsx)(s,{...e,open:t,onOpenChange:t=>{n(t),e.onOpenChange(t)}})]})}var d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{n(),d=a(),i(),c(),f=o(),t(),{expect:p,fn:m,screen:h}=__STORYBOOK_MODULE_TEST__,g=r.meta({title:`UI/ConfirmDialog`,component:s,args:{open:!1,onOpenChange:m(),variant:`destructive`,title:`Delete Node exit-us-03`,description:`This removes the node record from control plane management.`,confirmLabel:`Delete Node`,cancelLabel:`Cancel`,onConfirm:m()}}),_=g.story({render:e=>(0,f.jsx)(u,{...e}),play:async({canvas:e,userEvent:t})=>{await t.click(e.getByRole(`button`,{name:`Trigger Delete`}));let n=await h.findByRole(`alertdialog`);await p(n).toBeVisible()}}),v=g.story({args:{open:!0,variant:`conflict-409`,title:`Node Referenced by Active Chains`,description:`Unbind this node from all routing chains before removing it.`,blockingItems:[{label:`eu-xhttp-relay`,to:`/chains/1`},{label:`de-direct-vision`,to:`/chains/2`}]}}),y=[`Destructive`,`Conflict409`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <ConfirmDialogDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Trigger Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    await expect(dialog).toBeVisible();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    variant: 'conflict-409',
    title: 'Node Referenced by Active Chains',
    description: 'Unbind this node from all routing chains before removing it.',
    blockingItems: [
      { label: 'eu-xhttp-relay', to: '/chains/1' },
      { label: 'de-direct-vision', to: '/chains/2' },
    ],
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{v as Conflict409,_ as Destructive,y as __namedExportsOrder};