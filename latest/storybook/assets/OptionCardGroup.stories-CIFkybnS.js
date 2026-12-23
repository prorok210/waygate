import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-CpPRd-y1.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{bs as s,xs as c}from"./i18n-B6PUzQzk.js";function l({value:e,onValueChange:t,options:n,"aria-label":r,columns:i=3,className:a}){let o=(0,u.useId)(),c=(0,u.useRef)([]),l=(r,i)=>{let a=n.length;if(a<=1)return;let o=null;if(r.key===`ArrowRight`||r.key===`ArrowDown`?o=(i+1)%a:r.key===`ArrowLeft`||r.key===`ArrowUp`?o=(i-1+a)%a:r.key===`Home`?o=0:r.key===`End`&&(o=a-1),o===null)return;r.preventDefault();let s=n[o];s&&(s.value!==e&&t(s.value),c.current[o]?.focus())};return(0,d.jsx)(`div`,{role:`radiogroup`,"aria-label":r,className:s(`grid grid-cols-1 gap-2.5`,i===3?`sm:grid-cols-3`:`sm:grid-cols-2`,a),children:n.map((n,r)=>{let i=n.value===e,a=`${o}-title-${n.value}`,u=`${o}-desc-${n.value}`;return(0,d.jsxs)(`button`,{ref:e=>{c.current[r]=e},type:`button`,role:`radio`,"aria-checked":i,"aria-labelledby":a,"aria-describedby":u,tabIndex:i?0:-1,onClick:()=>{i||t(n.value)},onKeyDown:e=>l(e,r),className:s(`group flex cursor-pointer flex-col gap-1 rounded-md border px-3.5 py-2.5 text-left transition-colors`,`focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus-ring`,i?`border-accent-signal/55 bg-teal-tint/45`:`border-line-hairline bg-input/40 hover:border-line-control hover:bg-input/70`),children:[(0,d.jsxs)(`span`,{className:`flex items-center gap-2`,children:[(0,d.jsx)(`span`,{"aria-hidden":`true`,className:s(`inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full border transition-colors`,i?`border-accent-signal bg-accent-signal`:`border-line-control group-hover:border-fg-secondary`),children:i?(0,d.jsx)(`span`,{className:`h-1.5 w-1.5 rounded-full bg-surface`}):null}),(0,d.jsx)(`span`,{id:a,className:s(`text-[0.8125rem] font-medium transition-colors`,i?`text-fg`:`text-fg-secondary group-hover:text-fg`),children:n.label})]}),(0,d.jsx)(`span`,{id:u,className:`type-meta pl-5.5 text-fg-secondary`,children:n.description})]},n.value)})})}var u,d;function f(){return(f=e((()=>{u=a(),c(),d=o()})))()}function p(e){let[t,n]=(0,m.useState)(e.value);return(0,h.jsx)(l,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange(t)}})}var m,h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),m=a(),i(),f(),h=o(),t(),{expect:g,fn:_}=__STORYBOOK_MODULE_TEST__,v=[{value:`reality`,label:`REALITY`,description:`Stealth X25519 TLS camouflage without a cert`},{value:`tls`,label:`TLS 1.3`,description:`Native TLS with local PEM cert & key on Xray`},{value:`none`,label:`None (Loopback)`,description:`Localhost plaintext behind nginx, Caddy, or CDN`}],y=[{value:`explicit`,label:`Explicit endpoint`,description:`External CDN hostname or public IP address`},{value:`node`,label:`Managed cluster node`,description:`Cluster node that follows public IP updates automatically`}],b=r.meta({title:`Nodes/OptionCardGroup`,component:l,args:{value:`reality`,onValueChange:_(),options:v,"aria-label":`Client inbound security mode`,columns:3}}),x=b.story({render:e=>(0,h.jsx)(p,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`radio`,{name:`REALITY`}),r=e.getByRole(`radio`,{name:`TLS 1.3`}),i=e.getByRole(`radio`,{name:`None (Loopback)`});n.focus(),await t.keyboard(`{ArrowRight}`),await g(r).toHaveAttribute(`aria-checked`,`true`),await g(r).toHaveFocus(),await t.keyboard(`{End}`),await g(i).toHaveAttribute(`aria-checked`,`true`),await t.keyboard(`{Home}`),await g(n).toHaveAttribute(`aria-checked`,`true`),await t.keyboard(`{ArrowLeft}`),await g(i).toHaveAttribute(`aria-checked`,`true`)}}),S=b.story({render:e=>(0,h.jsx)(p,{...e,value:`explicit`,columns:2,"aria-label":`Split download target source`,options:y})}),C=b.story({globals:{locale:`ru`},render:e=>(0,h.jsx)(p,{...e,value:`tls`,"aria-label":`Режим безопасности клиентского входа`,options:[{value:`reality`,label:`REALITY`,description:`Скрытный TLS-камуфляж X25519 без сертификата`},{value:`tls`,label:`TLS 1.3`,description:`Нативный TLS с локальным PEM-сертификатом на Xray`},{value:`none`,label:`None (Loopback)`,description:`Plaintext на loopback за nginx, Caddy или CDN`}]})}),w=[`ThreeColumnKeyboardNavigation`,`TwoColumnSplitTargets`,`RussianLocale`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => (
    <OptionCardGroupDemo
      {...args}
      value="explicit"
      columns={2}
      aria-label="Split download target source"
      options={SPLIT_OPTIONS}
    />
  ),
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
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
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{C as RussianLocale,x as ThreeColumnKeyboardNavigation,S as TwoColumnSplitTargets,w as __namedExportsOrder};