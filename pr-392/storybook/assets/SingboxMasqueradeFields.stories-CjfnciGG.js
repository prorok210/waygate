import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CQSuq9ze.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{a as s,i as c,n as l,t as u}from"./SingboxMasqueradeFields-Cpyf9wR6.js";function d({initial:e,error:t}){let[n,r]=(0,f.useState)(e);return(0,p.jsx)(`div`,{className:`max-w-xl rounded-lg border border-line-hairline bg-surface p-4`,children:(0,p.jsx)(u,{idPrefix:`story-masq`,draft:n,errors:t?{masquerade:t}:{},onChange:r})})}var f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),f=a(),i(),s(),l(),p=o(),t(),{fn:m}=__STORYBOOK_MODULE_TEST__,h=e=>c({tag:`hy2-443`,enabled:!0,protocol:`hysteria2`,port:443,security_mode:`tls`,tls_cert_file:`/etc/sing-box/cert.pem`,tls_key_file:`/etc/sing-box/key.pem`,masquerade:e}),g=r.meta({title:`Nodes/SingboxMasqueradeFields`,component:u,parameters:{layout:`padded`},args:{idPrefix:`story-masq`,draft:h(),errors:{},onChange:m()}}),_=g.story({render:()=>(0,p.jsx)(d,{initial:h()})}),v=g.story({render:()=>(0,p.jsx)(d,{initial:h(`file:///var/lib/cover-site`)})}),y=g.story({render:()=>(0,p.jsx)(d,{initial:h({type:`proxy`,url:`https://example.com`,rewrite_host:!0})})}),b=g.story({render:()=>(0,p.jsx)(d,{initial:h({type:`string`,status_code:200,headers:{"Content-Type":`text/plain`},content:`ok`})})}),x=g.story({render:()=>(0,p.jsx)(d,{initial:h(`file:///var/lib/../etc`),error:`Enter an absolute local path (for example /var/lib/cover-site) without ".." or control characters.`})}),S=g.story({globals:{locale:`ru`},render:()=>(0,p.jsx)(d,{initial:h(`file:///var/lib/cover-site`)})}),C=[`Disabled`,`FileMode`,`ProxyRewriteHost`,`StringMode`,`FileValidationError`,`FileModeRussian`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <StatefulMasquerade initial={makeDraft()} />,
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => <StatefulMasquerade initial={makeDraft('file:///var/lib/cover-site')} />,
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft({ type: 'proxy', url: 'https://example.com', rewrite_host: true })}
    />
  ),
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft({
        type: 'string',
        status_code: 200,
        headers: { 'Content-Type': 'text/plain' },
        content: 'ok',
      })}
    />
  ),
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <StatefulMasquerade
      initial={makeDraft('file:///var/lib/../etc')}
      error='Enter an absolute local path (for example /var/lib/cover-site) without ".." or control characters.'
    />
  ),
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => <StatefulMasquerade initial={makeDraft('file:///var/lib/cover-site')} />,
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{_ as Disabled,v as FileMode,S as FileModeRussian,x as FileValidationError,y as ProxyRewriteHost,b as StringMode,C as __namedExportsOrder};