import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CRB3BNEj.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{t as s}from"./ui-4rTZ9vH-.js";import{Ii as c,L as l,M as u,j as d}from"./i18n-CljxgtYR.js";function f(e){let[t,n]=(0,p.useState)(!1);return(0,m.jsxs)(`div`,{children:[(0,m.jsx)(c,{variant:`primary`,onClick:()=>n(!0),children:`Open Dialog`}),(0,m.jsx)(l,{...e,open:t,onOpenChange:t=>{n(t),e.onOpenChange(t)},footer:({requestClose:e})=>(0,m.jsxs)(`div`,{className:`flex justify-end gap-2`,children:[(0,m.jsx)(c,{variant:`ghost`,onClick:e,children:`Cancel`}),(0,m.jsx)(c,{variant:`primary`,onClick:e,children:`Save Node`})]}),children:(0,m.jsx)(d,{id:`story-node-name`,label:`Node Name`,required:!0,children:(0,m.jsx)(u,{id:`story-node-name`,defaultValue:`core-de-02`})})})]})}var p,m,h,g,_,v,y,b,x,S;function C(){return(C=e((()=>{n(),p=a(),i(),s(),m=o(),t(),{expect:h,fn:g,screen:_,waitFor:v}=__STORYBOOK_MODULE_TEST__,y=r.meta({title:`UI/Dialog`,component:l,args:{open:!0,onOpenChange:g(),title:`Register Cluster Node`,description:`Connect an existing Linux node agent over the wg0 overlay.`,children:null}}),b=y.story({render:e=>(0,m.jsx)(f,{...e}),play:async({canvas:e,userEvent:t})=>{await t.click(e.getByRole(`button`,{name:`Open Dialog`}));let n=await _.findByRole(`dialog`);await v(()=>h(n).toBeVisible(),{timeout:5e3})}}),x=y.story({args:{open:!0,dirty:!0,size:`sm`},render:e=>(0,m.jsx)(l,{...e,footer:({requestClose:e})=>(0,m.jsxs)(`div`,{className:`flex justify-end gap-2`,children:[(0,m.jsx)(c,{variant:`ghost`,onClick:e,children:`Cancel`}),(0,m.jsx)(c,{variant:`primary`,onClick:e,children:`Apply`})]}),children:(0,m.jsx)(`p`,{className:`type-body text-fg-secondary`,children:`Closing a dirty dialog asks the operator to confirm before discarding edits.`})})}),S=[`Default`,`DirtyGuard`],b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <DialogDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: 'Open Dialog' }));
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible(), { timeout: 5_000 });
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...x.input.parameters?.docs?.source}}}})))()}C();export{b as Default,x as DirtyGuard,S as __namedExportsOrder};