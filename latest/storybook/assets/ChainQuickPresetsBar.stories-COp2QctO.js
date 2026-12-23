import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./ChainQuickPresetsBar-CyupVRot.js";var a,o,s,c,l,u,d,f;function p(){return(p=e((()=>{n(),r(),t(),{expect:a,fn:o,userEvent:s,within:c}=__STORYBOOK_MODULE_TEST__,l={title:`Chains/ChainQuickPresetsBar`,component:i,args:{onSelectPreset:o()}},u={play:async({canvasElement:e,args:t})=>{let n=c(e);await s.click(n.getByTestId(`chain-preset-xray-reality`)),a(t.onSelectPreset).toHaveBeenCalledWith(`xray-reality`)}},d={args:{disabled:!0}},f=[`Default`,`Disabled`],u.parameters={...u.parameters,docs:{...u.parameters?.docs,source:{originalSource:`{
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByTestId('chain-preset-xray-reality'));
    expect(args.onSelectPreset).toHaveBeenCalledWith('xray-reality');
  },
}`,...u.parameters?.docs?.source}}},d.parameters={...d.parameters,docs:{...d.parameters?.docs,source:{originalSource:`{
  args: {
    disabled: true,
  },
}`,...d.parameters?.docs?.source}}}})))()}p();export{u as Default,d as Disabled,f as __namedExportsOrder,l as default};