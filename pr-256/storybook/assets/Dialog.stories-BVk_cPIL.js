import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-btAWF-H-.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{Bt as s,Ot as c,_t as l,gt as u,u as d}from"./queryString-BWqIiREp.js";function f(e){let[t,n]=(0,p.useState)(!1);return(0,m.jsxs)(`div`,{children:[(0,m.jsx)(s,{variant:`primary`,onClick:()=>n(!0),children:`Open Dialog`}),(0,m.jsx)(c,{...e,open:t,onOpenChange:t=>{n(t),e.onOpenChange(t)},footer:({requestClose:e})=>(0,m.jsxs)(`div`,{className:`flex justify-end gap-2`,children:[(0,m.jsx)(s,{variant:`ghost`,onClick:e,children:`Cancel`}),(0,m.jsx)(s,{variant:`primary`,onClick:e,children:`Save Node`})]}),children:(0,m.jsx)(u,{id:`story-node-name`,label:`Node Name`,required:!0,children:(0,m.jsx)(l,{id:`story-node-name`,defaultValue:`core-de-02`})})})]})}var p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),p=a(),i(),d(),m=o(),t(),{expect:h,fn:g,screen:_}=__STORYBOOK_MODULE_TEST__,v=r.meta({title:`UI/Dialog`,component:c,args:{open:!0,onOpenChange:g(),title:`Register Cluster Node`,description:`Connect an existing Linux node agent over the wg0 overlay.`,children:null}}),y=v.story({render:e=>(0,m.jsx)(f,{...e}),play:async({canvas:e,userEvent:t})=>{await t.click(e.getByRole(`button`,{name:`Open Dialog`}));let n=await _.findByRole(`dialog`);await h(n).toBeVisible()}}),b=v.story({args:{open:!0,dirty:!0,size:`sm`},render:e=>(0,m.jsx)(c,{...e,footer:({requestClose:e})=>(0,m.jsxs)(`div`,{className:`flex justify-end gap-2`,children:[(0,m.jsx)(s,{variant:`ghost`,onClick:e,children:`Cancel`}),(0,m.jsx)(s,{variant:`primary`,onClick:e,children:`Apply`})]}),children:(0,m.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Closing a dirty dialog asks the operator to confirm before discarding edits.`})})}),x=[`Default`,`DirtyGuard`],y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <DialogDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Open Dialog' }));
    const dialog = await screen.findByRole('dialog');
    await expect(dialog).toBeVisible();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    open: true,
    dirty: true,
    size: 'sm',
  },
  render: (args) => (
    <Dialog
      {...args}
      footer={({ requestClose }) => (
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={requestClose}>
            Cancel
          </Button>
          <Button variant="primary" onClick={requestClose}>
            Apply
          </Button>
        </div>
      )}
    >
      <p className="type-body text-fg-secondary">
        Closing a dirty dialog asks the operator to confirm before discarding edits.
      </p>
    </Dialog>
  ),
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{y as Default,b as DirtyGuard,x as __namedExportsOrder};