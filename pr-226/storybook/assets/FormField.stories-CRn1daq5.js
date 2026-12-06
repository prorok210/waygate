import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-Cara1p0n.js";import{t as r}from"./jsx-runtime-DclU3Yl9.js";import{gt as i,ht as a,mt as o,u as s}from"./queryString-iEK3LcCe.js";var c,l,u,d;function f(){return(f=e((()=>{n(),s(),c=r(),l=t.meta({title:`UI/FormField`,component:o,args:{id:`story-agent-addr`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:null}}),u=l.story({render:()=>(0,c.jsxs)(`div`,{className:`flex max-w-md flex-col gap-4`,children:[(0,c.jsx)(o,{id:`ff-agent`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:(0,c.jsx)(a,{id:`ff-agent`,monospace:!0,defaultValue:`10.250.0.2:9223`})}),(0,c.jsx)(o,{id:`ff-sni`,label:`Public Domain`,error:`Must be a valid hostname (e.g. edge.example.com).`,children:(0,c.jsx)(a,{id:`ff-sni`,hasError:!0,defaultValue:`invalid host`})}),(0,c.jsx)(o,{id:`ff-note`,label:`Operator Note`,optional:!0,children:(0,c.jsx)(i,{id:`ff-note`,rows:2,placeholder:`Maintenance window or provider notes`})})]})}),d=[`States`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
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