import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{It as t,Lt as n,R as r,Rt as i,n as a,po as o,r as s}from"./iframe-BSG-BJGU.js";var c,l,u,d;function f(){return(f=e((()=>{a(),r(),c=o(),l=s.meta({title:`UI/FormField`,component:t,args:{id:`story-agent-addr`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:null}}),u=l.story({render:()=>(0,c.jsxs)(`div`,{className:`flex max-w-md flex-col gap-4`,children:[(0,c.jsx)(t,{id:`ff-agent`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:(0,c.jsx)(n,{id:`ff-agent`,monospace:!0,defaultValue:`10.250.0.2:9223`})}),(0,c.jsx)(t,{id:`ff-sni`,label:`Public Domain`,error:`Must be a valid hostname (e.g. edge.example.com).`,children:(0,c.jsx)(n,{id:`ff-sni`,hasError:!0,defaultValue:`invalid host`})}),(0,c.jsx)(t,{id:`ff-note`,label:`Operator Note`,optional:!0,children:(0,c.jsx)(i,{id:`ff-note`,rows:2,placeholder:`Maintenance window or provider notes`})})]})}),d=[`States`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex max-w-md flex-col gap-4">
      <FormField
        id="ff-agent"
        label="Agent Overlay Address"
        required
        helperText="Loopback or RFC 1918 / ULA host:port on wg0."
      >
        <TextInput id="ff-agent" monospace defaultValue="10.250.0.2:9223" />
      </FormField>
      <FormField id="ff-sni" label="Public Domain" error="Must be a valid hostname (e.g. edge.example.com).">
        <TextInput id="ff-sni" hasError defaultValue="invalid host" />
      </FormField>
      <FormField id="ff-note" label="Operator Note" optional>
        <Textarea id="ff-note" rows={2} placeholder="Maintenance window or provider notes" />
      </FormField>
    </div>
  ),
})`,...u.input.parameters?.docs?.source}}}})))()}f();export{u as States,d as __namedExportsOrder};