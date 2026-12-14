import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{Pt as r,Rt as i,c as a,n as o,s,t as c}from"./preview-DN-c9Yht.js";import{n as l,t as u}from"./NodeConfigPreviewView-B5KM8JTM.js";var d,f,p,m,h,g,_,v,y,b,x;function S(){return(S=e((()=>{n(),c(),i(),a(),l(),t(),{expect:d,fn:f,userEvent:p,within:m}=__STORYBOOK_MODULE_TEST__,h=JSON.stringify({inbounds:[{tag:`vless-in-client`,listen:`0.0.0.0`,port:8443,protocol:`vless`,streamSettings:{network:`xhttp`,security:`tls`,xhttpSettings:{path:`/wg-xhttp`,mode:`auto`,host:`cdn.example.com`},tlsSettings:{serverName:`origin.example.com`,alpn:[`h2`,`http/1.1`],rejectUnknownSni:!0,certificates:[{certificateFile:`/etc/ssl/certs/waygate.pem`,keyFile:`/etc/ssl/private/waygate.key`}]}}}]},null,2),g=s(r[0],`xray`,`managed`,{client_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`]}},r),_=o.meta({title:`Nodes/NodeConfigPreviewView`,component:u,args:{configFormat:`json`,renderedFilename:`config.json`,candidateText:h,candidateHash:`e4b2c109deadbeef`,secretsMasked:!1,revealSecrets:!1,previewPending:!1,subscriptionPreviews:g,onToggleRevealSecrets:f(),onCopy:f(),onClose:f()}}),v=_.story({play:async({canvasElement:e})=>{let t=m(e);await p.click(t.getByRole(`tab`,{name:`VLESS`})),await d(t.getByTestId(`node-config-preview-code`)).toHaveTextContent(`security=tls`),await p.click(t.getByRole(`tab`,{name:`Clash`})),await d(t.getByTestId(`node-config-preview-code`)).toHaveTextContent(`download-settings`)}}),y=_.story({args:{subscriptionPreviews:{vless:``,clash:``,singbox:``,xray:``,endpoints_count:0,synthetic:!0}},play:async({canvasElement:e})=>{let t=m(e);await p.click(t.getByRole(`tab`,{name:`VLESS`})),await d(t.getByText(/No subscription endpoints emitted/i)).toBeInTheDocument()}}),b=_.story({globals:{locale:`ru`}}),x=[`ConfigAndSubscriptionTabs`,`EmptyEndpointsWarning`,`RussianLocale`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('security=tls');
    await userEvent.click(canvas.getByRole('tab', { name: 'Clash' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('download-settings');
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    subscriptionPreviews: {
      vless: '',
      clash: '',
      singbox: '',
      xray: '',
      endpoints_count: 0,
      synthetic: true,
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByText(/No subscription endpoints emitted/i)).toBeInTheDocument();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...b.input.parameters?.docs?.source}}}})))()}S();export{v as ConfigAndSubscriptionTabs,y as EmptyEndpointsWarning,b as RussianLocale,x as __namedExportsOrder};