import{n as e}from"./rolldown-runtime-Dxh6kD9_.js";import{n as t,t as n}from"./preview-C1pniJAF.js";import{n as r,t as i}from"./http-response-BkOidJ8Q.js";import{n as a,t as o}from"./http-T9733LiY.js";import{a as s,d as c}from"./fixtures-DTO4psrU.js";import{n as l,t as u}from"./NodeTlsCertsCard-Dykt22J3.js";var d,f,p,m,h,g,_,v,y;function b(){return(b=e((()=>{a(),r(),n(),c(),l(),d={...s[0],public_domain:`edge.example.com`,dns_provider_id:2,core_config:{security_mode:`tls`,tls_cert_source:`managed_acme`,tls_acme_challenge:`dns01`,tls_sni:`edge.example.com`}},f=[{id:1,node_id:d.id,domain:`edge.example.com`,challenge_type:`dns01`,dns_provider_id:2,status:`valid`,not_before:`2026-06-01T00:00:00Z`,not_after:`2026-08-30T00:00:00Z`,issuer:`Let's Encrypt`,fingerprint_sha256:`0123456789abcdef`,has_cert:!0,created_at:`2026-06-01T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`},{id:2,node_id:d.id,domain:`ws.example.com`,challenge_type:`tls_alpn01`,status:`expiring`,not_before:`2026-03-10T00:00:00Z`,not_after:`2026-06-20T00:00:00Z`,issuer:`Let's Encrypt`,fingerprint_sha256:`fedcba9876543210`,has_cert:!0,created_at:`2026-03-10T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`}],p=t.meta({title:`Nodes/NodeTlsCertsCard`,component:u,parameters:{layout:`padded`,useMsw:!0},args:{node:d,coreConfig:d.core_config}}),m=p.story({beforeEach({msw:e}){e.use(o.get(`/api/v1/nodes/${d.id}/tls-certs`,()=>i.json({items:f})),o.post(`/api/v1/nodes/${d.id}/tls-certs/:certId/renew`,({params:e})=>i.json({...f[0],id:Number(e.certId),status:`valid`,not_after:`2026-09-15T00:00:00Z`})))}}),h=p.story({beforeEach({msw:e}){e.use(o.get(`/api/v1/nodes/${d.id}/tls-certs`,()=>i.json({items:[{id:3,node_id:d.id,domain:`pending.example.com`,challenge_type:`dns01`,status:`pending`,has_cert:!1,created_at:`2026-06-01T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`},{id:4,node_id:d.id,domain:`broken.example.com`,challenge_type:`tls_alpn01`,status:`error`,last_error:`TLS-ALPN-01 listener bind failed on port 443: address already in use`,has_cert:!1,created_at:`2026-06-01T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`}]})))}}),g=p.story({beforeEach({msw:e}){e.use(o.get(`/api/v1/nodes/${d.id}/tls-certs`,()=>i.json({items:[]})))}}),_=p.story({globals:{viewport:{value:`mobile390`,isRotated:!1}},beforeEach({msw:e}){e.use(o.get(`/api/v1/nodes/${d.id}/tls-certs`,()=>i.json({items:[{id:5,node_id:d.id,domain:`very-long-subdomain-edge-node-01-frankfurt-cluster.example.com`,challenge_type:`dns01`,status:`error`,not_after:`2026-07-01T00:00:00Z`,issuer:`Let's Encrypt Authority X3`,last_error:`ACME DNS-01 propagation timed out waiting for TXT _acme-challenge.very-long-subdomain-edge-node-01-frankfurt-cluster.example.com across authoritative resolvers`,has_cert:!0,created_at:`2026-06-01T00:00:00Z`,updated_at:`2026-06-01T00:00:00Z`}]})))}}),v=p.story({globals:{locale:`ru`},beforeEach({msw:e}){e.use(o.get(`/api/v1/nodes/${d.id}/tls-certs`,()=>i.json({items:f})))}}),y=[`ValidAndExpiring`,`PendingAndError`,`PendingConfigOnly`,`LongDomainAndErrorMobile`,`RussianLocale`],m.input.parameters={...m.input.parameters,docs:{...m.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get(\`/api/v1/nodes/\${baseNode.id}/tls-certs\`, () => HttpResponse.json({ items: sampleCerts })),
      http.post(\`/api/v1/nodes/\${baseNode.id}/tls-certs/:certId/renew\`, ({ params }) =>
        HttpResponse.json({
          ...sampleCerts[0]!,
          id: Number(params.certId),
          status: 'valid',
          not_after: '2026-09-15T00:00:00Z',
        }),
      ),
    );
  },
})`,...m.input.parameters?.docs?.source}}},h.input.parameters={...h.input.parameters,docs:{...h.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get(\`/api/v1/nodes/\${baseNode.id}/tls-certs\`, () =>
        HttpResponse.json({
          items: [
            {
              id: 3,
              node_id: baseNode.id,
              domain: 'pending.example.com',
              challenge_type: 'dns01',
              status: 'pending',
              has_cert: false,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
            {
              id: 4,
              node_id: baseNode.id,
              domain: 'broken.example.com',
              challenge_type: 'tls_alpn01',
              status: 'error',
              last_error: 'TLS-ALPN-01 listener bind failed on port 443: address already in use',
              has_cert: false,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
    );
  },
})`,...h.input.parameters?.docs?.source}}},g.input.parameters={...g.input.parameters,docs:{...g.input.parameters?.docs,source:{originalSource:`meta.story({
  beforeEach({ msw }) {
    msw.use(http.get(\`/api/v1/nodes/\${baseNode.id}/tls-certs\`, () => HttpResponse.json({ items: [] })));
  },
})`,...g.input.parameters?.docs?.source}}},_.input.parameters={..._.input.parameters,docs:{..._.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { viewport: { value: 'mobile390', isRotated: false } },
  beforeEach({ msw }) {
    msw.use(
      http.get(\`/api/v1/nodes/\${baseNode.id}/tls-certs\`, () =>
        HttpResponse.json({
          items: [
            {
              id: 5,
              node_id: baseNode.id,
              domain: 'very-long-subdomain-edge-node-01-frankfurt-cluster.example.com',
              challenge_type: 'dns01',
              status: 'error',
              not_after: '2026-07-01T00:00:00Z',
              issuer: "Let's Encrypt Authority X3",
              last_error:
                'ACME DNS-01 propagation timed out waiting for TXT _acme-challenge.very-long-subdomain-edge-node-01-frankfurt-cluster.example.com across authoritative resolvers',
              has_cert: true,
              created_at: '2026-06-01T00:00:00Z',
              updated_at: '2026-06-01T00:00:00Z',
            },
          ],
        }),
      ),
    );
  },
})`,..._.input.parameters?.docs?.source}}},v.input.parameters={...v.input.parameters,docs:{...v.input.parameters?.docs,source:{originalSource:`meta.story({
  globals: { locale: 'ru' },
  beforeEach({ msw }) {
    msw.use(
      http.get(\`/api/v1/nodes/\${baseNode.id}/tls-certs\`, () => HttpResponse.json({ items: sampleCerts })),
    );
  },
})`,...v.input.parameters?.docs?.source}}}})))()}b();export{_ as LongDomainAndErrorMobile,h as PendingAndError,g as PendingConfigOnly,v as RussianLocale,m as ValidAndExpiring,y as __namedExportsOrder};