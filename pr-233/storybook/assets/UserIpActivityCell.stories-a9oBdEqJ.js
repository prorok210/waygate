import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-D5jUAFjg.js";import{n as a,t as o}from"./UserIpActivityCell-CKN1kRH8.js";var s,c,l,u,d,f,p,m,h,g,_,v;function y(){return(y=e((()=>{n(),i(),a(),t(),{expect:s,screen:c}=__STORYBOOK_MODULE_TEST__,l=[{ip:`198.51.100.42`,subscriptionId:1,subscriptionName:`macbook-pro`,subscriptionStatus:`active`},{ip:`203.0.113.77`,subscriptionId:1,subscriptionName:`macbook-pro`,subscriptionStatus:`active`},{ip:`192.0.2.10`,subscriptionId:2,subscriptionName:`travel-router`,subscriptionStatus:`limited`}],u=r.meta({title:`Users/UserIpActivityCell`,component:o,args:{entries:l}}),d=u.story({play:async({canvas:e,userEvent:t})=>{let n=e.getByTestId(`user-ip-activity-trigger`);await s(e.getByTestId(`user-ip-activity-primary`)).toHaveTextContent(`198.51.100.42`),await s(e.getByTestId(`user-ip-activity-more`)).toHaveTextContent(`+2 more`),await t.click(n);let r=await c.findByTestId(`user-ip-activity-popover`);await s(r).toBeVisible()}}),f=u.story({args:{entries:[l[0]]}}),p=u.story({args:{entries:[]}}),m=u.story({args:{entries:[{ip:`192.0.2.84`,subscriptionId:null,subscriptionName:null,subscriptionStatus:null}]}}),h=u.story({args:{entries:[{ip:`2001:db8:85a3:0:0:8a2e:370:7334`,subscriptionId:42,subscriptionName:`engineering-corporate-workstation-eu-central-primary`,subscriptionStatus:`active`},{ip:`2001:db8:cafe:11::99`,subscriptionId:43,subscriptionName:`mobile-backup-relay-profile`,subscriptionStatus:`disabled`}]}}),g=u.story({globals:{viewport:{value:`mobile2`,isRotated:!1}}}),_=u.story({globals:{locale:`ru`},play:async({canvasElement:e})=>{await s(e.textContent).toContain(`ещё 2`)}}),v=[`MultipleIps`,`SingleIp`,`Offline`,`UnattributedUserFallback`,`LongIPv6AndLongSubscriptionName`,`MobileViewport`,`RussianLocale`],d.input.parameters={...d.input.parameters,docs:{...d.input.parameters?.docs,source:{originalSource:`meta.story({
  play: async ({ canvas, userEvent }) => {
    const trigger = canvas.getByTestId('user-ip-activity-trigger');
    await expect(canvas.getByTestId('user-ip-activity-primary')).toHaveTextContent('198.51.100.42');
    await expect(canvas.getByTestId('user-ip-activity-more')).toHaveTextContent('+2 more');

    await userEvent.click(trigger);
    const popover = await screen.findByTestId('user-ip-activity-popover');
    await expect(popover).toBeVisible();
  },
})`,...d.input.parameters?.docs?.source}}},f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: [MULTI_ENTRIES[0]!],
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: [],
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: [
      {
        ip: '192.0.2.84',
        subscriptionId: null,
        subscriptionName: null,
        subscriptionStatus: null,
      },
    ],
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    entries: [
      {
        ip: '2001:db8:85a3:0:0:8a2e:370:7334',
        subscriptionId: 42,
        subscriptionName: 'engineering-corporate-workstation-eu-central-primary',
        subscriptionStatus: 'active',
      },
      {
        ip: '2001:db8:cafe:11::99',
        subscriptionId: 43,
        subscriptionName: 'mobile-backup-relay-profile',
        subscriptionStatus: 'disabled',
      },
    ],
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    viewport: { value: 'mobile2', isRotated: false },
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    await expect(canvasElement.textContent).toContain('ещё 2');
  },
})`,..._.input.parameters?.docs?.source}}}})))()}y();export{h as LongIPv6AndLongSubscriptionName,g as MobileViewport,d as MultipleIps,p as Offline,_ as RussianLocale,f as SingleIp,m as UnattributedUserFallback,v as __namedExportsOrder};