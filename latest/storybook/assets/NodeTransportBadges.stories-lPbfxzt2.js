import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CzKw292N.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{c as o,r as s}from"./fixtures-CIl3XDD7.js";import{n as c,t as l}from"./NodeTransportBadges-B8r_om5Z.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C,w,T,E,D,O;function k(){return(k=e((()=>{n(),i(),o(),c(),u=a(),t(),{expect:d,userEvent:f,within:p}=__STORYBOOK_MODULE_TEST__,m={...s[0],name:`edge-ws-05`,client_transport:`ws`,transit_transport:`xhttp`,config_mode:`raw`},h={...s[1],name:`relay-raw-06`,config_mode:`raw`},g=r.meta({title:`Nodes/NodeTransportBadges`,component:l,args:{node:s[0]}}),_=g.story({args:{node:s[0]}}),v=g.story({args:{node:s[1]}}),y=g.story({args:{node:s[2]}}),b=g.story({args:{node:m}}),x=g.story({args:{node:h}}),S=g.story({args:{node:s[3]}}),C=[...s,m,h],w=()=>(0,u.jsx)(`div`,{className:`flex flex-col gap-4`,children:C.map(e=>(0,u.jsxs)(`div`,{className:`flex items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5`,children:[(0,u.jsx)(`span`,{className:`type-mono-sm w-32 shrink-0 pt-0.5 text-fg-secondary`,children:e.name}),(0,u.jsx)(l,{node:e})]},e.name))}),T=g.story({render:w,play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill-label-lower`)),n=Array.from(e.querySelectorAll(`.waygate-pill-label`));await d(t.length).toBeGreaterThanOrEqual(4),await d(n.length).toBeGreaterThanOrEqual(2);for(let e of[...t,...n])await d(getComputedStyle(e).lineHeight).toBe(`12px`)}}),E=g.story({globals:{locale:`ru`},render:w}),D=g.story({args:{node:s[0],compact:!0},play:async({canvasElement:e})=>{let t=p(e),n=t.getByTestId(`node-transport-extra-inbounds`);await d(n).toHaveTextContent(`xhttp`),await d(t.getByTestId(`node-transport-extra-overflow`)).toHaveTextContent(`+2`),await f.click(n);let r=await p(document.body).findByTestId(`node-transport-extra-inbounds-popover`);await d(r).toHaveTextContent(`vision-2443`),await d(r).toHaveTextContent(`cdn-ws`)}}),O=[`XrayManaged`,`HaproxyL4`,`VisionTemplateOverride`,`XrayExtendedRawOverride`,`HaproxyRawOverride`,`AgentOnlyUnconfigured`,`AllVariants`,`RussianLocale`,`CompactTableMultiInbound`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[0]!,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[1]!,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[2]!,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayExtendedRawNode,
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyRawNode,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[3]!,
  },
})`,...S.input.parameters?.docs?.source}}},T.input.parameters={...T.input.parameters,docs:{...T.input.parameters?.docs,source:{originalSource:`meta.story({
  render: renderAllVariants,
  play: async ({ canvasElement }) => {
    const lowerLabels = Array.from(canvasElement.querySelectorAll('.waygate-pill-label-lower'));
    const capLabels = Array.from(canvasElement.querySelectorAll('.waygate-pill-label'));
    await expect(lowerLabels.length).toBeGreaterThanOrEqual(4);
    await expect(capLabels.length).toBeGreaterThanOrEqual(2);
    for (const label of [...lowerLabels, ...capLabels]) {
      await expect(getComputedStyle(label).lineHeight).toBe('12px');
    }
  },
})`,...T.input.parameters?.docs?.source}}},E.input.parameters={...E.input.parameters,docs:{...E.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllVariants,
})`,...E.input.parameters?.docs?.source}}},D.input.parameters={...D.input.parameters,docs:{...D.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[0]!,
    compact: true,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const trigger = canvas.getByTestId('node-transport-extra-inbounds');
    await expect(trigger).toHaveTextContent('xhttp');
    await expect(canvas.getByTestId('node-transport-extra-overflow')).toHaveTextContent('+2');
    await userEvent.click(trigger);
    const popover = await within(document.body).findByTestId('node-transport-extra-inbounds-popover');
    await expect(popover).toHaveTextContent('vision-2443');
    await expect(popover).toHaveTextContent('cdn-ws');
  },
})`,...D.input.parameters?.docs?.source}}}})))()}k();export{S as AgentOnlyUnconfigured,T as AllVariants,D as CompactTableMultiInbound,v as HaproxyL4,x as HaproxyRawOverride,E as RussianLocale,y as VisionTemplateOverride,b as XrayExtendedRawOverride,_ as XrayManaged,O as __namedExportsOrder};