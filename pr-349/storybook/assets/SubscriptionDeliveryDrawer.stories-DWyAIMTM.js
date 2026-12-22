import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./runtime-DS1TRcCX.js";import{n as r,t as i}from"./preview-BU7OyY4m.js";import{i as a,r as o,t as s}from"./handlers-BC7Ud5CE.js";import{c,r as l}from"./fixtures-BzAWiTYN.js";import{a as u,r as d,t as f}from"./fixturesEntities-BWABlNUK.js";import{n as p,t as m}from"./SubscriptionDeliveryDrawer-DOPDJvpX.js";var h,g,_,v,y,b,x,S,C;function w(){return(w=e((()=>{n(),u(),c(),o(),i(),p(),t(),{expect:h,fn:g,screen:_,within:v}=__STORYBOOK_MODULE_TEST__,y=d[0],b=r.meta({title:`Subscriptions/SubscriptionDeliveryDrawer`,component:m,parameters:{useMsw:!0},args:{open:!0,onOpenChange:g(),subscriptionId:y.id,initialSubscription:y,chains:f,nodes:l,onEditSubscription:g()},beforeEach({msw:e}){a(),e.use(...s)}}),x=b.story({play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Rotate Token/i}));let n=await _.findByRole(`alertdialog`);await h(v(n).getByRole(`radio`,{name:/Revoke & reissue credentials \+ subscription link/i})).toBeChecked(),await h(v(n).getByRole(`radio`,{name:/Rotate subscription link only/i})).not.toBeChecked()}}),S=b.story({globals:{locale:`ru`},play:async({userEvent:e})=>{let t=await _.findByRole(`dialog`);await e.click(v(t).getByRole(`button`,{name:/Обновить токен/i}));let n=await _.findByRole(`alertdialog`);await h(v(n).getByRole(`radio`,{name:/Отозвать и перевыпустить учётные данные \+ ссылку/i})).toBeChecked(),await h(v(n).getByRole(`radio`,{name:/Обновить только ссылку подписки/i})).not.toBeChecked()}}),C=[`RotateTokenTwoModeDialog`,`RotateTokenTwoModeDialogRussian`],x.input.parameters={...x.input.parameters,docs:{...x.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Rotate Token/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Revoke & reissue credentials \\+ subscription link/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Rotate subscription link only/i,
      }),
    ).not.toBeChecked();
  },
})`,...x.input.parameters?.docs?.source}}},S.input.parameters={...S.input.parameters,docs:{...S.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ userEvent }) => {
    const drawer = await screen.findByRole('dialog');
    await userEvent.click(within(drawer).getByRole('button', { name: /Обновить токен/i }));
    const alertDialog = await screen.findByRole('alertdialog');
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Отозвать и перевыпустить учётные данные \\+ ссылку/i,
      }),
    ).toBeChecked();
    await expect(
      within(alertDialog).getByRole('radio', {
        name: /Обновить только ссылку подписки/i,
      }),
    ).not.toBeChecked();
  },
})`,...S.input.parameters?.docs?.source}}}})))()}w();export{x as RotateTokenTwoModeDialog,S as RotateTokenTwoModeDialogRussian,C as __namedExportsOrder};