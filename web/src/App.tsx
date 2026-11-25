export function App() {
  return (
    <main className="wg-shell">
      <section className="wg-card" aria-label="Waygate Control Plane">
        <span className="wg-badge">Embedded TypeScript SPA</span>
        <h1>waygate</h1>
        <p>
          Lightweight Go control plane and Xray node-agent stack. Frontend assets
          are compiled to static files and linked into <code>waygated</code> via{" "}
          <code>go:embed</code> with zero Node.js runtime on servers.
        </p>
        <ul className="wg-list">
          <li>Admin UI &amp; API isolated on loopback / WireGuard overlay</li>
          <li>Read-only Subscription listener separated from Admin routes</li>
          <li>Mutual mTLS between control plane and node agents</li>
        </ul>
      </section>
    </main>
  );
}
