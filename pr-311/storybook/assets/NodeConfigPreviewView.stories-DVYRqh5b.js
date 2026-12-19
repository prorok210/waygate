import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-ClUdAu7I.js";import{c as a,r as o}from"./fixtures-ukhovYUR.js";import{n as s,t as c}from"./fixturesSubPreview-Dic-8uBe.js";import{n as l,t as u}from"./NodeConfigPreviewView-Dtx2ppXK.js";var d,f,p,m,h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),i(),a(),s(),l(),t(),{expect:d,fn:f,userEvent:p,within:m}=__STORYBOOK_MODULE_TEST__,h=JSON.stringify({inbounds:[{tag:`vless-in-client`,listen:`0.0.0.0`,port:8443,protocol:`vless`,streamSettings:{network:`xhttp`,security:`tls`,xhttpSettings:{path:`/wg-xhttp`,mode:`auto`,host:`cdn.example.com`},tlsSettings:{serverName:`origin.example.com`,alpn:[`h2`,`http/1.1`],rejectUnknownSni:!0,certificates:[{certificateFile:`/etc/ssl/certs/waygate.pem`,keyFile:`/etc/ssl/private/waygate.key`}]}}}]},null,2),g=c(o[0],`xray`,`managed`,{client_transport:`xhttp`,security_mode:`tls`,tls_cert_file:`/etc/ssl/certs/waygate.pem`,tls_key_file:`/etc/ssl/private/waygate.key`,tls_sni:`origin.example.com`,tls_alpn:[`h2`,`http/1.1`],cdn_host:`edge-cdn.example.com`,cdn_port:443,xhttp_host:`cdn.example.com`,xhttp_download:{enabled:!0,target_mode:`explicit`,address:`dl-cdn.example.com`,port:443,security:`tls`,sni:`dl-cdn.example.com`,alpn:[`h2`]}},o),_=r.meta({title:`Nodes/NodeConfigPreviewView`,component:u,args:{configFormat:`json`,renderedFilename:`config.json`,candidateText:h,candidateHash:`e4b2c109deadbeef`,secretsMasked:!1,revealSecrets:!1,previewPending:!1,subscriptionPreviews:g,onToggleRevealSecrets:f(),onCopy:f(),onClose:f()}}),v=_.story({play:async({canvasElement:e})=>{let t=m(e);await p.click(t.getByRole(`tab`,{name:`VLESS`})),await d(t.getByTestId(`node-config-preview-code`)).toHaveTextContent(`security=tls`),await p.click(t.getByRole(`tab`,{name:`Clash`})),await d(t.getByTestId(`node-config-preview-code`)).toHaveTextContent(`download-settings`)}}),y=_.story({args:{subscriptionPreviews:{vless:``,clash:``,singbox:``,xray:``,endpoints_count:0,synthetic:!0}},play:async({canvasElement:e})=>{let t=m(e);await p.click(t.getByRole(`tab`,{name:`VLESS`})),await d(t.getByText(/No subscription endpoints emitted/i)).toBeInTheDocument()}}),b=_.story({globals:{locale:`ru`}}),x=_.story({args:{candidateText:``,candidateHash:``,previewPending:!0,subscriptionPreviews:null}}),S=_.story({args:{subscriptionPreviews:{vless:`vless://00000000-0000-4000-8000-000000000001@very-long-edge-cdn-hostname-eu-central-01.example.com:443?encryption=none&security=tls&sni=origin-eu-central-01.example.com&fp=firefox&alpn=h2%2Chttp%2F1.1&type=xhttp&host=cdn-edge.example.com&path=%2Fwg-xhttp-very-long-custom-path&mode=packet-up&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22downloadSettings%22%3A%7B%22address%22%3A%22dl-cdn-eu-central-01.example.com%22%2C%22port%22%3A443%2C%22network%22%3A%22xhttp%22%2C%22security%22%3A%22tls%22%7D%7D#Waygate-EU-CDN-Split`,clash:g?.clash??``,singbox:g?.singbox??``,xray:g?.xray??``,endpoints_count:1,synthetic:!1}},play:async({canvasElement:e})=>{let t=m(e);await p.click(t.getByRole(`tab`,{name:`VLESS`})),await d(t.getByTestId(`node-config-preview-code`)).toHaveTextContent(`dl-cdn-eu-central-01`)}}),C=[`ConfigAndSubscriptionTabs`,`EmptyEndpointsWarning`,`RussianLocale`,`LoadingState`,`LongLinesOverflow`],v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    candidateText: '',
    candidateHash: '',
    previewPending: true,
    subscriptionPreviews: null,
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    subscriptionPreviews: {
      vless:
        'vless://00000000-0000-4000-8000-000000000001@very-long-edge-cdn-hostname-eu-central-01.example.com:443?encryption=none&security=tls&sni=origin-eu-central-01.example.com&fp=firefox&alpn=h2%2Chttp%2F1.1&type=xhttp&host=cdn-edge.example.com&path=%2Fwg-xhttp-very-long-custom-path&mode=packet-up&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%2C%22downloadSettings%22%3A%7B%22address%22%3A%22dl-cdn-eu-central-01.example.com%22%2C%22port%22%3A443%2C%22network%22%3A%22xhttp%22%2C%22security%22%3A%22tls%22%7D%7D#Waygate-EU-CDN-Split',
      clash: sampleSubPreviews?.clash ?? '',
      singbox: sampleSubPreviews?.singbox ?? '',
      xray: sampleSubPreviews?.xray ?? '',
      endpoints_count: 1,
      synthetic: false,
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole('tab', { name: 'VLESS' }));
    await expect(canvas.getByTestId('node-config-preview-code')).toHaveTextContent('dl-cdn-eu-central-01');
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{v as ConfigAndSubscriptionTabs,y as EmptyEndpointsWarning,x as LoadingState,S as LongLinesOverflow,b as RussianLocale,C as __namedExportsOrder};