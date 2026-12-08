import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DfApt3td.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./HopCapsule-D4nJwj9Z.js";var c,l,u,d,f,p,m,h,g;function _(){return(_=e((()=>{n(),i(),o(),c=a(),t(),{expect:l}=__STORYBOOK_MODULE_TEST__,u=r.meta({title:`Chains/HopCapsule`,component:s,args:{hopIndex:0,kind:`node`,role:`client_termination`,name:`core-de-02`,coreOrProtocol:`xray`,port:443,isDefaultPort:!1,address:`192.0.2.10`}}),d=u.story({args:{hopIndex:0,kind:`node`,role:`client_termination`,name:`exit-us-03`,coreOrProtocol:`xray`,port:0,isDefaultPort:!0,address:`203.0.113.77`},play:async({canvasElement:e})=>{await l(e.textContent).toContain(`:443 (default)`),await l(e.textContent).not.toMatch(/:auto/i)}}),f=u.story({args:{hopIndex:0,kind:`node`,role:`entry_relay`,name:`edge-eu-ha`,coreOrProtocol:`haproxy`,port:8443,isDefaultPort:!0,address:`198.51.100.42`},play:async({canvasElement:e})=>{await l(e.textContent).toContain(`:8443 (default)`)}}),p=u.story({args:{port:9443,isDefaultPort:!1}}),m=u.story({render:()=>(0,c.jsxs)(`div`,{className:`grid max-w-3xl grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3`,children:[(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:0,kind:`node`,role:`entry_relay`,name:`edge-eu-01`,coreOrProtocol:`haproxy`,port:8443,isDefaultPort:!0,address:`198.51.100.42`})}),(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:1,kind:`node`,role:`client_termination`,name:`core-de-02-very-long-hostname-truncates`,coreOrProtocol:`xray`,port:8444,address:`192.0.2.10`})}),(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:2,kind:`gateway`,role:`egress`,name:`gw-egress-01`,coreOrProtocol:`vless`,port:443,address:`203.0.113.55`})}),(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:2,kind:`node`,role:`egress`,name:`drop-blackhole-exit`,coreOrProtocol:`xray`,port:null,isBlackhole:!0,address:`blackhole`})}),(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:1,kind:`node`,role:`client_termination`,name:`target`,coreOrProtocol:`xray`,port:443,address:`192.0.2.10`,isDropTarget:!0})}),(0,c.jsx)(`div`,{className:`h-[108px]`,children:(0,c.jsx)(s,{hopIndex:0,kind:`node`,role:`client_termination`,name:`dragging-node`,coreOrProtocol:`xray`,port:9443,address:`192.0.2.10`,isDragging:!0})})]})}),h=u.story({globals:{locale:`ru`},args:{hopIndex:0,kind:`node`,role:`client_termination`,name:`exit-us-03`,coreOrProtocol:`xray`,port:443,isDefaultPort:!0,address:`203.0.113.77`},play:async({canvasElement:e})=>{await l(e.textContent).toContain(`:443 (по умолч.)`),await l(e.textContent).not.toMatch(/:auto/i)}}),g=[`XrayDefaultPort`,`HaproxyCustomDefaultPort`,`ExplicitCustomPort`,`AllRolesAndEdgeCases`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'client_termination',
    name: 'exit-us-03',
    coreOrProtocol: 'xray',
    port: 0,
    isDefaultPort: true,
    address: '203.0.113.77',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (default)');
    await expect(canvasElement.textContent).not.toMatch(/:auto/i);
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'entry_relay',
    name: 'edge-eu-ha',
    coreOrProtocol: 'haproxy',
    port: 8443,
    isDefaultPort: true,
    address: '198.51.100.42',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':8443 (default)');
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    port: 9443,
    isDefaultPort: false,
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="grid max-w-3xl grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={0}
          kind="node"
          role="entry_relay"
          name="edge-eu-01"
          coreOrProtocol="haproxy"
          port={8443}
          isDefaultPort
          address="198.51.100.42"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={1}
          kind="node"
          role="client_termination"
          name="core-de-02-very-long-hostname-truncates"
          coreOrProtocol="xray"
          port={8444}
          address="192.0.2.10"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={2}
          kind="gateway"
          role="egress"
          name="gw-egress-01"
          coreOrProtocol="vless"
          port={443}
          address="203.0.113.55"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={2}
          kind="node"
          role="egress"
          name="drop-blackhole-exit"
          coreOrProtocol="xray"
          port={null}
          isBlackhole
          address="blackhole"
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={1}
          kind="node"
          role="client_termination"
          name="target"
          coreOrProtocol="xray"
          port={443}
          address="192.0.2.10"
          isDropTarget
        />
      </div>
      <div className="h-[108px]">
        <HopCapsule
          hopIndex={0}
          kind="node"
          role="client_termination"
          name="dragging-node"
          coreOrProtocol="xray"
          port={9443}
          address="192.0.2.10"
          isDragging
        />
      </div>
    </div>
  ),
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  args: {
    hopIndex: 0,
    kind: 'node',
    role: 'client_termination',
    name: 'exit-us-03',
    coreOrProtocol: 'xray',
    port: 443,
    isDefaultPort: true,
    address: '203.0.113.77',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain(':443 (по умолч.)');
    await expect(canvasElement.textContent).not.toMatch(/:auto/i);
  },
})`,...h.input.parameters?.docs?.source}}}})))()}_();export{m as AllRolesAndEdgeCases,p as ExplicitCustomPort,f as HaproxyCustomDefaultPort,h as RussianLocale,d as XrayDefaultPort,g as __namedExportsOrder};