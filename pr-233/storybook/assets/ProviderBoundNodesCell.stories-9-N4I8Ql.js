import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{C as r,Ot as i,S as a,Tt as o,n as s,t as c}from"./preview-DfApt3td.js";var l,u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),i(),c(),r(),t(),{expect:l,fn:u,screen:d,within:f}=__STORYBOOK_MODULE_TEST__,p=Array.from({length:65},(e,t)=>({...o[0],id:200+t,name:`node-cluster-${String(t+1).padStart(3,`0`)}`})),m=s.meta({title:`Providers/ProviderBoundNodesCell`,component:a,args:{nodes:o.slice(0,3),onSelectNode:u()}}),h=m.story({args:{nodes:[]},play:async({canvasElement:e})=>{let t=f(e);await l(t.getByTestId(`provider-bound-nodes-zero`)).toHaveTextContent(`0`)}}),g=m.story({play:async({canvasElement:e,userEvent:t})=>{let n=f(e).getByTestId(`provider-bound-nodes-trigger`);await l(n).toHaveTextContent(`3`),await t.click(n);let r=await d.findByTestId(`provider-bound-nodes-popover`);await l(f(r).getByText(o[0].name)).toBeVisible()}}),_=m.story({args:{nodes:p},play:async({canvasElement:e,userEvent:t})=>{let n=f(e);await t.click(n.getByTestId(`provider-bound-nodes-trigger`));let r=await d.findByTestId(`provider-bound-nodes-popover`);await l(f(r).getByText(`Showing 50 of 65 nodes`)).toBeVisible(),await t.type(f(r).getByPlaceholderText(`Filter bound nodes…`),`065`),await l(f(r).getByText(`node-cluster-065`)).toBeVisible()}}),v=[`ZeroNodes`,`FewNodesHoverPopover`,`LargeListWithFilterAndCap`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    nodes: [],
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('provider-bound-nodes-zero')).toHaveTextContent('0');
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement, userEvent }) => {
    const canvas = within(canvasElement);
    const trigger = canvas.getByTestId('provider-bound-nodes-trigger');
    await expect(trigger).toHaveTextContent('3');
    await userEvent.click(trigger);
    const popover = await screen.findByTestId('provider-bound-nodes-popover');
    await expect(within(popover).getByText(MOCK_NODES[0]!.name)).toBeVisible();
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{g as FewNodesHoverPopover,_ as LargeListWithFilterAndCap,h as ZeroNodes,v as __namedExportsOrder};