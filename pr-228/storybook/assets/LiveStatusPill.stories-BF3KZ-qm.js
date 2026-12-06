import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{D as t,E as n}from"./emotion-EJbHKSKA.js";import{n as r,t as i}from"./preview-DUiIXkY2.js";import{t as a}from"./jsx-runtime-DclU3Yl9.js";import{n as o,t as s}from"./LiveStatusPill-CnNpAEit.js";var c,l,u,d,f,p,m,h;function g(){return(g=e((()=>{n(),i(),o(),c=a(),t(),{expect:l,fn:u}=__STORYBOOK_MODULE_TEST__,d=r.meta({title:`Live/LiveStatusPill`,component:s,args:{state:`live`,paused:!1,onTogglePaused:u(),onReconnect:u()}}),f=d.story({render:()=>(0,c.jsxs)(`div`,{className:`flex flex-wrap items-center gap-3`,children:[(0,c.jsx)(s,{state:`live`,paused:!1,onTogglePaused:u()}),(0,c.jsx)(s,{state:`paused`,paused:!0,onTogglePaused:u()}),(0,c.jsx)(s,{state:`connecting`,onReconnect:u()}),(0,c.jsx)(s,{state:`reconnecting`,onReconnect:u()}),(0,c.jsx)(s,{state:`polling`,onReconnect:u()})]}),play:async({canvasElement:e})=>{let t=Array.from(e.querySelectorAll(`.waygate-pill`));await l(t).toHaveLength(5);for(let e of t)await l(e.querySelector(`.waygate-pill-label, .waygate-pill-label-lower`)).not.toBeNull()}}),p=d.story({args:{state:`live`,paused:!1},play:async({canvas:e,userEvent:t,args:n})=>{let r=e.getByRole(`button`,{name:/pause live updates/i});await t.click(r),await l(n.onTogglePaused).toHaveBeenCalledTimes(1)}}),m=d.story({globals:{locale:`ru`},render:()=>(0,c.jsxs)(`div`,{className:`flex flex-wrap items-center gap-3`,children:[(0,c.jsx)(s,{state:`live`,paused:!1,onTogglePaused:u()}),(0,c.jsx)(s,{state:`paused`,paused:!0,onTogglePaused:u()}),(0,c.jsx)(s,{state:`polling`,onReconnect:u()})]})}),h=[`AllStates`,`InteractivePauseToggle`,`RussianLocale`],f.input.parameters={...f.input.parameters,docs:{...f.input.parameters?.docs,source:{originalSource:`meta.story({
  render: () => (
    <div className="flex flex-wrap items-center gap-3">
      <LiveStatusPill state="live" paused={false} onTogglePaused={fn()} />
      <LiveStatusPill state="paused" paused onTogglePaused={fn()} />
      <LiveStatusPill state="connecting" onReconnect={fn()} />
      <LiveStatusPill state="reconnecting" onReconnect={fn()} />
      <LiveStatusPill state="polling" onReconnect={fn()} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    const pills = Array.from(canvasElement.querySelectorAll('.waygate-pill'));
    await expect(pills).toHaveLength(5);
    for (const pill of pills) {
      await expect(pill.querySelector('.waygate-pill-label, .waygate-pill-label-lower')).not.toBeNull();
    }
  },
})`,...f.input.parameters?.docs?.source}}},p.input.parameters={...p.input.parameters,docs:{...p.input.parameters?.docs,source:{originalSource:`meta.story({
  args: {
    state: 'live',
    paused: false,
  },
  play: async ({ canvas, userEvent, args }) => {
    const pauseBtn = canvas.getByRole('button', { name: /pause live updates/i });
    await userEvent.click(pauseBtn);
    await expect(args.onTogglePaused).toHaveBeenCalledTimes(1);
  },
})`,...p.input.parameters?.docs?.source}}},m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  render: () => (
    <div className="flex flex-wrap items-center gap-3">
      <LiveStatusPill state="live" paused={false} onTogglePaused={fn()} />
      <LiveStatusPill state="paused" paused onTogglePaused={fn()} />
      <LiveStatusPill state="polling" onReconnect={fn()} />
    </div>
  ),
})`,...m.input.parameters?.docs?.source}}}})))()}g();export{f as AllStates,p as InteractivePauseToggle,m as RussianLocale,h as __namedExportsOrder};