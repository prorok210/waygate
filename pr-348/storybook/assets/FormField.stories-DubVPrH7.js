import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DyqBaB5V.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{t as s}from"./ui-VHn_y71e.js";import{A as c,M as l,T as u,j as d}from"./i18n-B312Lnqn.js";function f(){let[e,t]=(0,p.useState)(`example-password-token`);return(0,m.jsx)(`div`,{className:`flex max-w-md flex-col gap-4`,children:(0,m.jsx)(c,{id:`ff-secret`,label:`Password`,required:!0,helperText:`Stored encrypted at rest.`,children:(0,m.jsx)(u,{id:`ff-secret`,value:e,onChange:e=>t(e.target.value),copyable:!0})})})}var p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),p=a(),i(),s(),m=o(),t(),{expect:h,userEvent:g}=__STORYBOOK_MODULE_TEST__,_=r.meta({title:`UI/FormField`,component:c,args:{id:`story-agent-addr`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:null}}),v=_.story({render:()=>(0,m.jsxs)(`div`,{className:`flex max-w-md flex-col gap-4`,children:[(0,m.jsx)(c,{id:`ff-agent`,label:`Agent Overlay Address`,required:!0,helperText:`Loopback or RFC 1918 / ULA host:port on wg0.`,children:(0,m.jsx)(d,{id:`ff-agent`,monospace:!0,defaultValue:`10.250.0.2:9223`})}),(0,m.jsx)(c,{id:`ff-sni`,label:`Public Domain`,error:`Must be a valid hostname (e.g. edge.example.com).`,children:(0,m.jsx)(d,{id:`ff-sni`,hasError:!0,defaultValue:`invalid host`})}),(0,m.jsx)(c,{id:`ff-note`,label:`Operator Note`,optional:!0,children:(0,m.jsx)(l,{id:`ff-note`,rows:2,placeholder:`Maintenance window or provider notes`})})]})}),y=_.story({render:()=>(0,m.jsx)(f,{}),play:async({canvas:e})=>{let t=e.getByLabelText(/Password/);await g.click(t);let n=getComputedStyle(t);await h(n.outlineStyle).toBe(`none`),await h(n.boxShadow).toBe(`none`);let r=t.closest(`.waygate-composite-input`);await h(r).not.toBeNull();let i=getComputedStyle(r);await h(i.borderRadius).toBe(`8px`),await h(i.outlineStyle).toBe(`none`),await h(i.boxShadow).not.toBe(`none`)}}),b=[`States`,`SecretInputFocused`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <SecretInputDemo />,
  play: async ({ canvas }) => {
    const input = canvas.getByLabelText(/Password/);
    await userEvent.click(input);
    const inputStyle = getComputedStyle(input);
    await expect(inputStyle.outlineStyle).toBe('none');
    await expect(inputStyle.boxShadow).toBe('none');

    const wrapper = input.closest('.waygate-composite-input');
    await expect(wrapper).not.toBeNull();
    const wrapperStyle = getComputedStyle(wrapper!);
    await expect(wrapperStyle.borderRadius).toBe('8px');
    await expect(wrapperStyle.outlineStyle).toBe('none');
    await expect(wrapperStyle.boxShadow).not.toBe('none');
  },
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{y as SecretInputFocused,v as States,b as __namedExportsOrder};