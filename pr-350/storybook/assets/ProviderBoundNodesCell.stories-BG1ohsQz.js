import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BTQYVoiJ.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-BzAWiTYN.js";import{n as c,t as l}from"./ProviderBoundNodesCell-D74S2FEN.js";var u,d,f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),o(),i(),c(),u=a(),t(),{expect:d,fn:f,screen:p,within:m}=__STORYBOOK_MODULE_TEST__,h=Array.from({length:65},(e,t)=>({...s[0],id:200+t,name:`node-cluster-${String(t+1).padStart(3,`0`)}`})),g=r.meta({title:`Providers/ProviderBoundNodesCell`,component:l,args:{nodes:s.slice(0,3),onSelectNode:f()}}),_=g.story({args:{nodes:[]},play:async({canvasElement:e,userEvent:t})=>{let n=m(e),r=n.getByTestId(`provider-bound-nodes-zero`);await d(r).toHaveTextContent(`0`),await d(r.className).toContain(`waygate-pill`),await d(r.className).toContain(`mono`),await d(r.className).toContain(`px-2.5`),await d(n.queryByRole(`button`)).not.toBeInTheDocument(),await t.click(r),await d(p.queryByTestId(`provider-bound-nodes-popover`)).not.toBeInTheDocument()}}),v=g.story({render:()=>(0,u.jsxs)(`div`,{className:`inline-flex flex-col items-start gap-2 rounded-md border border-line-hairline bg-surface p-3`,children:[(0,u.jsx)(l,{nodes:[]}),(0,u.jsx)(l,{nodes:s.slice(0,1)}),(0,u.jsx)(l,{nodes:s.slice(0,3)}),(0,u.jsx)(l,{nodes:h})]}),play:async({canvasElement:e})=>{let t=m(e),n=t.getByTestId(`provider-bound-nodes-zero`),r=t.getAllByTestId(`provider-bound-nodes-trigger`)[0].querySelector(`.waygate-pill`);await d(r).not.toBeNull();let i=n.getBoundingClientRect(),a=r.getBoundingClientRect(),o=n.querySelector(`.waygate-pill-label`),s=r.querySelector(`.waygate-pill-label`);await d(o).not.toBeNull(),await d(s).not.toBeNull();let c=o.getBoundingClientRect(),l=s.getBoundingClientRect(),u=c.top-i.top,f=l.top-a.top;await d(Math.abs(i.height-a.height)).toBeLessThanOrEqual(.5),await d(Math.abs(i.left-a.left)).toBeLessThanOrEqual(.5),await d(Math.abs(i.width-a.width)).toBeLessThanOrEqual(.5),await d(Math.abs(c.left-l.left)).toBeLessThanOrEqual(.5),await d(Math.abs(u-f)).toBeLessThanOrEqual(.5),await d(getComputedStyle(n).cursor).not.toBe(`pointer`)}}),y=g.story({play:async({canvasElement:e,userEvent:t})=>{let n=m(e).getByTestId(`provider-bound-nodes-trigger`);await d(n).toHaveTextContent(`3`),await t.click(n);let r=await p.findByTestId(`provider-bound-nodes-popover`);await d(m(r).getByText(s[0].name)).toBeVisible()}}),b=g.story({args:{nodes:h},play:async({canvasElement:e,userEvent:t})=>{let n=m(e);await t.click(n.getByTestId(`provider-bound-nodes-trigger`));let r=await p.findByTestId(`provider-bound-nodes-popover`);await d(m(r).getByText(`Showing 50 of 65 nodes`)).toBeVisible(),await t.type(m(r).getByPlaceholderText(`Filter bound nodes…`),`065`),await d(m(r).getByText(`node-cluster-065`)).toBeVisible()}}),x=[`ZeroNodes`,`AlignmentComparison`,`FewNodesHoverPopover`,`LargeListWithFilterAndCap`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
  },
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    const pill = canvas.getByTestId('provider-bound-nodes-zero');
    await expect(pill).toHaveTextContent('0');
    await expect(pill.className).toContain('waygate-pill');
    await expect(pill.className).toContain('mono');
    await expect(pill.className).toContain('px-2.5');
    await expect(canvas.queryByRole('button')).not.toBeInTheDocument();
    await userEvent.click(pill);
    await expect(screen.queryByTestId('provider-bound-nodes-popover')).not.toBeInTheDocument();
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="inline-flex flex-col items-start gap-2 rounded-md border border-line-hairline bg-surface p-3">
      <ProviderBoundNodesCell nodes={[]} />
      <ProviderBoundNodesCell nodes={MOCK_NODES.slice(0, 1)} />
      <ProviderBoundNodesCell nodes={MOCK_NODES.slice(0, 3)} />
      <ProviderBoundNodesCell nodes={MANY_NODES} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const zeroPill = canvas.getByTestId('provider-bound-nodes-zero');
    const triggers = canvas.getAllByTestId('provider-bound-nodes-trigger');
    const singleDigitPill = triggers[0]!.querySelector('.waygate-pill');
    await expect(singleDigitPill).not.toBeNull();

    const zeroRect = zeroPill.getBoundingClientRect();
    const nonZeroRect = singleDigitPill!.getBoundingClientRect();
    const zeroLabel = zeroPill.querySelector('.waygate-pill-label');
    const nonZeroLabel = singleDigitPill!.querySelector('.waygate-pill-label');
    await expect(zeroLabel).not.toBeNull();
    await expect(nonZeroLabel).not.toBeNull();

    const zeroLabelRect = zeroLabel!.getBoundingClientRect();
    const nonZeroLabelRect = nonZeroLabel!.getBoundingClientRect();
    const zeroLabelOffsetY = zeroLabelRect.top - zeroRect.top;
    const nonZeroLabelOffsetY = nonZeroLabelRect.top - nonZeroRect.top;
    await expect(Math.abs(zeroRect.height - nonZeroRect.height)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroRect.left - nonZeroRect.left)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroRect.width - nonZeroRect.width)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroLabelRect.left - nonZeroLabelRect.left)).toBeLessThanOrEqual(0.5);
    await expect(Math.abs(zeroLabelOffsetY - nonZeroLabelOffsetY)).toBeLessThanOrEqual(0.5);
    await expect(getComputedStyle(zeroPill).cursor).not.toBe('pointer');
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    const trigger = canvas.getByTestId('provider-bound-nodes-trigger');
    await expect(trigger).toHaveTextContent('3');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    await expect(within(popover).getByText(MOCK_NODES[0]!.name)).toBeVisible();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: MANY_NODES,
  },
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('provider-bound-nodes-trigger'));
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    await expect(within(popover).getByText('Showing 50 of 65 nodes')).toBeVisible();
    await userEvent.type(within(popover).getByPlaceholderText('Filter bound nodes…'), '065');
    await expect(within(popover).getByText('node-cluster-065')).toBeVisible();
  },
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{v as AlignmentComparison,y as FewNodesHoverPopover,b as LargeListWithFilterAndCap,_ as ZeroNodes,x as __namedExportsOrder};