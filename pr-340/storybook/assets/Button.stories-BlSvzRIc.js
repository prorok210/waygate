import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-Bmw6Je9U.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{t as o}from"./ui-19s4JyCt.js";import{Vi as s,bt as c,ia as l,oa as u,xt as d}from"./i18n-K_NnnFAP.js";var f,p,m,h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),i(),o(),f=a(),t(),{expect:p,fn:m}=__STORYBOOK_MODULE_TEST__,h=r.meta({title:`UI/Button`,component:c,args:{children:`Sync Node`,onClick:m()}}),g=h.story({args:{variant:`primary`,leftIcon:(0,f.jsx)(l,{size:14}),children:`Add Node`}}),_=h.story({args:{variant:`secondary`,leftIcon:(0,f.jsx)(u,{size:14})}}),v=h.story({args:{variant:`ghost`,children:`Reset Filters`}}),y=h.story({args:{variant:`danger`,leftIcon:(0,f.jsx)(s,{size:14}),children:`Delete Node`}}),b=h.story({args:{variant:`danger-outline`,children:`Revoke Token`}}),x=h.story({args:{variant:`danger-ghost`,size:`sm`,leftIcon:(0,f.jsx)(s,{size:14}),children:`Remove`}}),S=h.story({args:{variant:`primary`,loading:!0,children:`Applying Config`},play:async({canvas:e})=>{let t=e.getByRole(`button`,{name:`Applying Config`});await p(t).toHaveAttribute(`aria-busy`,`true`),await p(t).toBeDisabled()}}),C=h.story({render:e=>(0,f.jsxs)(`div`,{className:`flex flex-wrap items-center gap-3`,children:[(0,f.jsx)(c,{...e,variant:`primary`,size:`md`}),(0,f.jsx)(c,{...e,variant:`secondary`,size:`sm`}),(0,f.jsx)(c,{variant:`icon-only`,size:`md`,"aria-label":`Refresh fleet`,onClick:e.onClick,children:(0,f.jsx)(u,{size:16})}),(0,f.jsx)(d,{"aria-label":`Close panel`,onClick:e.onClick})]})}),w=[`Primary`,`Secondary`,`Ghost`,`Danger`,`DangerOutline`,`DangerGhost`,`Loading`,`Sizes`],g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'primary',
    leftIcon: <Plus size={14} />,
    children: 'Add Node',
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'secondary',
    leftIcon: <Refresh size={14} />,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'ghost',
    children: 'Reset Filters',
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'danger',
    leftIcon: <CloseIcon size={14} />,
    children: 'Delete Node',
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'danger-outline',
    children: 'Revoke Token',
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'danger-ghost',
    size: 'sm',
    leftIcon: <CloseIcon size={14} />,
    children: 'Remove',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    variant: 'primary',
    loading: true,
    children: 'Applying Config',
  },
  play: async ({ canvas }) => {
    const button = canvas.getByRole('button', { name: 'Applying Config' });
    await expect(button).toHaveAttribute('aria-busy', 'true');
    await expect(button).toBeDisabled();
  },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <div className="flex flex-wrap items-center gap-3">
      <Button {...args} variant="primary" size="md" />
      <Button {...args} variant="secondary" size="sm" />
      <Button variant="icon-only" size="md" aria-label="Refresh fleet" onClick={args.onClick}>
        <Refresh size={16} />
      </Button>
      <CloseButton aria-label="Close panel" onClick={args.onClick} />
    </div>
  ),
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{y as Danger,x as DangerGhost,b as DangerOutline,v as Ghost,S as Loading,g as Primary,_ as Secondary,C as Sizes,w as __namedExportsOrder};