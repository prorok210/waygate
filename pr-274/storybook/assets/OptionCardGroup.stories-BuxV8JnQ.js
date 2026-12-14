import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-C99cEvvj.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{n as s,t as c}from"./OptionCardGroup-Bq-kI5c7.js";function l(e){let[t,n]=(0,u.useState)(e.value);return(0,d.jsx)(c,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange(t)}})}var u,d,f,p,m,h,g,_,v,y,b;function x(){return(x=e((()=>{n(),u=a(),i(),s(),d=o(),t(),{expect:f,fn:p}=__STORYBOOK_MODULE_TEST__,m=[{value:`reality`,label:`REALITY`,description:`Stealth X25519 TLS camouflage without a cert`},{value:`tls`,label:`TLS 1.3`,description:`Native TLS with local PEM cert & key on Xray`},{value:`none`,label:`None (Loopback)`,description:`Localhost plaintext behind nginx, Caddy, or CDN`}],h=[{value:`explicit`,label:`Explicit endpoint`,description:`External CDN hostname or public IP address`},{value:`node`,label:`Managed cluster node`,description:`Cluster node that follows IP rotations automatically`}],g=r.meta({title:`Nodes/OptionCardGroup`,component:c,args:{value:`reality`,onValueChange:p(),options:m,"aria-label":`Client inbound security mode`,columns:3}}),_=g.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`REALITY`}),r=e.getByRole(`radio`,{name:`TLS 1.3`}),i=e.getByRole(`radio`,{name:`None (Loopback)`});n.focus(),await t.keyboard(`{ArrowRight}`),await f(r).toHaveAttribute(`aria-checked`,`true`),await f(r).toHaveFocus(),await t.keyboard(`{End}`),await f(i).toHaveAttribute(`aria-checked`,`true`),await t.keyboard(`{Home}`),await f(n).toHaveAttribute(`aria-checked`,`true`),await t.keyboard(`{ArrowLeft}`),await f(i).toHaveAttribute(`aria-checked`,`true`)}}),v=g.story({render:e=>(0,d.jsx)(l,{...e,value:`explicit`,columns:2,"aria-label":`Split download target source`,options:h})}),y=g.story({globals:{locale:`ru`},render:e=>(0,d.jsx)(l,{...e,value:`tls`,"aria-label":`Режим безопасности клиентского входа`,options:[{value:`reality`,label:`REALITY`,description:`Скрытный TLS-камуфляж X25519 без сертификата`},{value:`tls`,label:`TLS 1.3`,description:`Нативный TLS с локальным PEM-сертификатом на Xray`},{value:`none`,label:`None (Loopback)`,description:`Plaintext на loopback за nginx, Caddy или CDN`}]})}),b=[`ThreeColumnKeyboardNavigation`,`TwoColumnSplitTargets`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <OptionCardGroupDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const reality = canvas.getByRole('radio', { name: 'REALITY' });
    const tls = canvas.getByRole('radio', { name: 'TLS 1.3' });
    const none = canvas.getByRole('radio', { name: 'None (Loopback)' });

    reality.focus();
    await userEvent.keyboard('{ArrowRight}');
    await expect(tls).toHaveAttribute('aria-checked', 'true');
    await expect(tls).toHaveFocus();

    await userEvent.keyboard('{End}');
    await expect(none).toHaveAttribute('aria-checked', 'true');

    await userEvent.keyboard('{Home}');
    await expect(reality).toHaveAttribute('aria-checked', 'true');

    await userEvent.keyboard('{ArrowLeft}');
    await expect(none).toHaveAttribute('aria-checked', 'true');
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <OptionCardGroupDemo
      {...args}
      value="explicit"
      columns={2}
      aria-label="Split download target source"
      options={SPLIT_OPTIONS}
    />
  ),
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: (args) => (
    <OptionCardGroupDemo
      {...args}
      value="tls"
      aria-label="Режим безопасности клиентского входа"
      options={[
        { value: 'reality', label: 'REALITY', description: 'Скрытный TLS-камуфляж X25519 без сертификата' },
        { value: 'tls', label: 'TLS 1.3', description: 'Нативный TLS с локальным PEM-сертификатом на Xray' },
        {
          value: 'none',
          label: 'None (Loopback)',
          description: 'Plaintext на loopback за nginx, Caddy или CDN',
        },
      ]}
    />
  ),
})`,...y.input.parameters?.docs?.source}}}})))()}x();export{y as RussianLocale,_ as ThreeColumnKeyboardNavigation,v as TwoColumnSplitTargets,b as __namedExportsOrder};