import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-d1mH9DQG.js";import{n as a,t as o}from"./OnlineIpsList-nbc7QS5Z.js";var s,c,l,u,d,f,p,m,h,g,_;function v(){return(v=e((()=>{n(),i(),a(),t(),{expect:s,screen:c}=__STORYBOOK_MODULE_TEST__,l=r.meta({title:`Subscriptions/OnlineIpsList`,component:o,args:{ips:[`192.0.2.10`,`198.51.100.20`,`203.0.113.30`,`2001:db8::40`]}}),u=l.story({play:async({canvas:e,userEvent:t})=>{await s(e.getAllByTestId(`online-ip-chip`)).toHaveLength(3),await s(e.getByTestId(`online-ips-overflow`)).toHaveTextContent(`+1`),await t.click(e.getByTestId(`online-ips-trigger`));let n=await c.findByTestId(`online-ips-popover`);await s(n).toBeVisible(),await s(n).toHaveTextContent(`2001:db8::40`)}}),d=l.story({args:{ips:[`198.51.100.42`,`203.0.113.77`,`192.0.2.10`]}}),f=l.story({args:{ips:[`198.51.100.42`]}}),p=l.story({args:{ips:[]}}),m=l.story({args:{ips:[`192.0.2.10`,`192.0.2.11`,`198.51.100.20`,`198.51.100.21`,`203.0.113.30`,`203.0.113.31`,`2001:db8:85a3:0:0:8a2e:370:7334`,`2001:db8:cafe:11::99`]}}),h=l.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),g=l.story({globals:{locale:`ru`}}),_=[`OverflowWithHoverPopover`,`ColumnUpToThree`,`SingleIp`,`Offline`,`ManyIpsScrollable`,`MobileViewport`,`RussianLocale`],u.input.parameters={...u.input.parameters,docs:{...u.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getAllByTestId('online-ip-chip')).toHaveLength(3);
    await expect(canvas.getByTestId('online-ips-overflow')).toHaveTextContent('+1');

    await userEvent.click(canvas.getByTestId('online-ips-trigger'));
    const popover = await screen.findByTestId('online-ips-popover');
    await expect(popover).toBeVisible();
    await expect(popover).toHaveTextContent('2001:db8::40');
  },
})`,...u.input.parameters?.docs?.source}}},d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ips: ['198.51.100.42', '203.0.113.77', '192.0.2.10'],
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ips: ['198.51.100.42'],
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ips: [],
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    ips: [
      '192.0.2.10',
      '192.0.2.11',
      '198.51.100.20',
      '198.51.100.21',
      '203.0.113.30',
      '203.0.113.31',
      '2001:db8:85a3:0:0:8a2e:370:7334',
      '2001:db8:cafe:11::99',
    ],
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
})`,...g.input.parameters?.docs?.source}}}})))()}v();export{d as ColumnUpToThree,m as ManyIpsScrollable,h as MobileViewport,p as Offline,u as OverflowWithHoverPopover,g as RussianLocale,f as SingleIp,_ as __namedExportsOrder};