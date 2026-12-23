import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-DDQmsGnH.js";import{t as a}from"./react-Dl6wxFMh.js";import{t as o}from"./jsx-runtime-DclU3Yl9.js";import{bt as s,xt as c}from"./ui--vE8L8kD.js";function l(e){let[t,n]=(0,u.useState)(e.value??``);return(0,d.jsx)(s,{...e,value:t,onValueChange:t=>{n(t),e.onValueChange?.(t)}})}var u,d,f,p,m,h,g,_,v,y,b,x,S,C,w;function T(){return(T=e((()=>{n(),u=a(),i(),c(),d=o(),t(),{expect:f,fn:p,screen:m}=__STORYBOOK_MODULE_TEST__,h=[{value:`100201`,label:`core-de-02-vm — 192.0.2.10`,description:`Bound to core-de-02 · fsn1 · cpx21 · running`,disabled:!0},{value:`100401`,label:`edge-fi-05-vm — 198.51.100.105`,description:`hel1 · cpx11 · running`,keywords:`hel1-dc2 100401`},{value:`100501`,label:`edge-nl-06-vm — 203.0.113.106`,description:`nbg1 · cx22 · running`,keywords:`nbg1-dc3 100501`}],g=r.meta({title:`UI/Combobox`,component:s,args:{id:`story-combobox`,ariaLabel:`Select server from provider`,placeholder:`Search or choose cloud VM...`,options:h,value:``,onValueChange:p()}}),_=g.story({render:e=>(0,d.jsx)(l,{...e}),play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`combobox`,{name:`Select server from provider`});await t.click(n),await t.type(n,`hel1`);let r=await m.findByRole(`option`,{name:/edge-fi-05-vm/i});await t.click(r),await f(n).toHaveValue(`edge-fi-05-vm — 198.51.100.105`)}}),v=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{value:`100401`}}),y=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{options:[],emptyText:`No matching servers found.`},play:async({canvas:e,userEvent:t})=>{let n=e.getByRole(`combobox`,{name:`Select server from provider`});await t.click(n),await f(await m.findByText(`No matching servers found.`)).toBeInTheDocument()}}),b=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{hasError:!0,value:``}}),x=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{disabled:!0,value:`100401`}}),S=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{value:`100401`},globals:{viewport:{value:`mobile`}}}),C=g.story({render:e=>(0,d.jsx)(l,{...e}),args:{ariaLabel:`Выбрать сервер у провайдера`,placeholder:`Начните вводить или выберите сервер...`,emptyText:`Подходящих серверов не найдено.`,clearLabel:`Сбросить`,toggleLabel:`Показать список серверов`,value:`100401`},globals:{locale:`ru`}}),w=[`Default`,`WithSelectedValue`,`EmptyNoMatches`,`ErrorState`,`Disabled`,`MobileViewport`,`RussianLocale`],_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  play: async ({ canvas, userEvent }) => {
    const input = canvas.getByRole('combobox', { name: 'Select server from provider' });
    await userEvent.click(input);
    await userEvent.type(input, 'hel1');
    const opt = await screen.findByRole('option', { name: /edge-fi-05-vm/i });
    await userEvent.click(opt);
    await expect(input).toHaveValue('edge-fi-05-vm — 198.51.100.105');
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    value: '100401',
  },
})`,...v.input.parameters?.docs?.source}}},y.input.parameters={...y.input.parameters,docs:{...y.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    options: [],
    emptyText: 'No matching servers found.',
  },
  play: async ({ canvas, userEvent }) => {
    const input = canvas.getByRole('combobox', { name: 'Select server from provider' });
    await userEvent.click(input);
    await expect(await screen.findByText('No matching servers found.')).toBeInTheDocument();
  },
})`,...y.input.parameters?.docs?.source}}},b.input.parameters={...b.input.parameters,docs:{...b.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    hasError: true,
    value: '',
  },
})`,...b.input.parameters?.docs?.source}}},x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    disabled: true,
    value: '100401',
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    value: '100401',
  },
  globals: { viewport: { value: 'mobile' } },
})`,...S.input.parameters?.docs?.source}}},C.input.parameters={...C.input.parameters,docs:{...C.input.parameters?.docs,source:{originalSource:`meta.story({
  render: (args) => <InteractiveCombobox {...args} />,
  args: {
    ariaLabel: 'Выбрать сервер у провайдера',
    placeholder: 'Начните вводить или выберите сервер...',
    emptyText: 'Подходящих серверов не найдено.',
    clearLabel: 'Сбросить',
    toggleLabel: 'Показать список серверов',
    value: '100401',
  },
  globals: { locale: 'ru' },
})`,...C.input.parameters?.docs?.source}}}})))()}T();export{_ as Default,x as Disabled,y as EmptyNoMatches,b as ErrorState,S as MobileViewport,C as RussianLocale,v as WithSelectedValue,w as __namedExportsOrder};