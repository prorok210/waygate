import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BZExU-2b.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{et as o,t as s}from"./ui-MeYxPwNX.js";import{Ii as c}from"./i18n-BlHiPZjR.js";var l,u,d,f,p,m;function h(){return(h=e((()=>{n(),i(),s(),l=a(),t(),{expect:u,screen:d}=__STORYBOOK_MODULE_TEST__,f=r.meta({title:`UI/HoverPopover`,component:o,args:{trigger:(0,l.jsx)(c,{variant:`secondary`,children:`2 chains`}),children:null}}),p=f.story({render:()=>(0,l.jsx)(`div`,{className:`p-4`,children:(0,l.jsx)(o,{openDelay:0,closeDelay:50,contentTestId:`story-hover-popover`,trigger:(0,l.jsx)(c,{variant:`secondary`,size:`sm`,children:`2 chains`}),children:(0,l.jsxs)(`div`,{className:`flex flex-col gap-1`,children:[(0,l.jsx)(`span`,{className:`type-header text-fg-secondary`,children:`Bound Chains`}),(0,l.jsx)(`span`,{className:`type-mono-sm text-accent-signal`,children:`eu-xhttp-relay`}),(0,l.jsx)(`span`,{className:`type-mono-sm text-accent-signal`,children:`de-direct-vision`})]})})}),play:async({canvas:e,userEvent:t})=>{await t.click(e.getByRole(`button`,{name:`2 chains`}));let n=await d.findByTestId(`story-hover-popover`);await u(n).toBeVisible()}}),m=[`Default`],p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="p-4">
      <HoverPopover
        openDelay={0}
        closeDelay={50}
        contentTestId="story-hover-popover"
        trigger={
          <Button variant="secondary" size="sm">
            2 chains
          </Button>
        }
      >
        <div className="flex flex-col gap-1">
          <span className="type-header text-fg-secondary">Bound Chains</span>
          <span className="type-mono-sm text-accent-signal">eu-xhttp-relay</span>
          <span className="type-mono-sm text-accent-signal">de-direct-vision</span>
        </div>
      </HoverPopover>
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('button', { name: '2 chains' }));
    const popover = await screen.findByTestId('story-hover-popover');
    await expect(popover).toBeVisible();
  },
})`,...p.input.parameters?.docs?.source}}}})))()}h();export{p as Default,m as __namedExportsOrder};