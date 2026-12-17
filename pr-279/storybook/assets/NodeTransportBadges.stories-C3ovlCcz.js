import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-ByRFCLAr.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{i as o,l as s}from"./fixtures-s7_lKReF.js";import{n as c,t as l}from"./NodeTransportBadges-lMrAeHc5.js";var u,d,f,p,m,h,g,_,v,y,b,x,S,C,w,T;function E(){return(E=e((()=>{n(),i(),s(),c(),u=a(),t(),{expect:d}=__STORYBOOK_MODULE_TEST__,f={...o[0],name:`edge-ws-05`,client_transport:`ws`,transit_transport:`xhttp`,config_mode:`raw`},p={...o[1],name:`relay-raw-06`,config_mode:`raw`},m=r.meta({title:`Nodes/NodeTransportBadges`,component:l,args:{node:o[0]}}),h=m.story({args:{node:o[0]}}),g=m.story({args:{node:o[1]}}),_=m.story({args:{node:o[2]}}),v=m.story({args:{node:f}}),y=m.story({args:{node:p}}),b=m.story({args:{node:o[3]}}),x=[...o,f,p],S=()=>(0,u.jsx)(`div`,{className:`flex flex-col gap-4`,children:x.map(e=>(0,u.jsxs)(`div`,{className:`flex items-start gap-4 rounded-md border border-line-divider bg-elevated px-3 py-2.5`,children:[(0,u.jsx)(`span`,{className:`type-mono-sm w-32 shrink-0 pt-0.5 text-fg-secondary`,children:e.name}),(0,u.jsx)(l,{node:e})]},e.name))}),C=m.story({render:S,play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill-label-lower`)),n=Array.from(e.querySelectorAll(`.waygate-pill-label`));await d(t.length).toBeGreaterThanOrEqual(4),await d(n.length).toBeGreaterThanOrEqual(2);for(let e of[...t,...n])await d(getComputedStyle(e).lineHeight).toBe(`12px`)}}),w=m.story({globals:{locale:`ru`},render:S}),T=[`XrayManaged`,`HaproxyL4`,`VisionTemplateOverride`,`XrayExtendedRawOverride`,`HaproxyRawOverride`,`AgentOnlyUnconfigured`,`AllVariants`,`RussianLocale`],h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[0]!,
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[1]!,
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[2]!,
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: xrayExtendedRawNode,
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: haproxyRawNode,
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    node: MOCK_NODES[3]!,
  },
})`,...b.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...C.input.parameters?.docs?.source}}},w.input.parameters={...w.input.parameters,docs:{...w.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  render: renderAllVariants,
})`,...w.input.parameters?.docs?.source}}}})))()}E();export{b as AgentOnlyUnconfigured,C as AllVariants,g as HaproxyL4,y as HaproxyRawOverride,w as RussianLocale,_ as VisionTemplateOverride,v as XrayExtendedRawOverride,h as XrayManaged,T as __namedExportsOrder};