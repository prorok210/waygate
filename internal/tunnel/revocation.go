package tunnel

import (
	"context"
	"crypto/tls"
	"time"
)

func extractPeerCertSerial(cs tls.ConnectionState) string {
	if len(cs.PeerCertificates) == 0 || cs.PeerCertificates[0].SerialNumber == nil {
		return ""
	}
	return normalizePeerCertSerial(cs.PeerCertificates[0].SerialNumber.Text(16))
}

func (s *Server) startRevocationSyncLoops(runCtx context.Context) {
	if s.isCertRevoked != nil || s.listRevokedSerials != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runPeriodicRevocationSync(runCtx)
		}()
	}
	if s.watchRevocations != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			_ = s.watchRevocations(runCtx, s.handleRevocationNotification)
		}()
	}
}

func (s *Server) runPeriodicRevocationSync(ctx context.Context) {
	ticker := time.NewTicker(s.revocationSyncInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.enforceRevocations(ctx)
		}
	}
}

func (s *Server) handleRevocationNotification(serialHex string) {
	norm := normalizePeerCertSerial(serialHex)
	if norm == "" {
		return
	}
	closed := s.registry.CloseByCertSerial(norm)
	if closed > 0 {
		s.logger.Warn("reverse tunnel closed by live certificate revocation",
			"cert_serial", norm,
			"sessions_closed", closed,
		)
	}
	if s.onCertRevoked != nil {
		s.onCertRevoked(norm)
	}
}

func (s *Server) enforceRevocations(ctx context.Context) {
	sessions := s.registry.ListSessions()
	if len(sessions) == 0 {
		return
	}
	if s.listRevokedSerials != nil {
		s.enforceRevocationsFromList(ctx, sessions)
		return
	}
	if s.isCertRevoked == nil {
		return
	}
	for _, info := range sessions {
		if info.PeerCertSerial == "" {
			continue
		}
		checkCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
		revoked, err := s.isCertRevoked(checkCtx, info.PeerCertSerial)
		cancel()
		if err != nil {
			continue
		}
		if revoked {
			s.handleRevocationNotification(info.PeerCertSerial)
		}
	}
}

func (s *Server) enforceRevocationsFromList(ctx context.Context, sessions map[int64]SessionInfo) {
	checkCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
	serials, err := s.listRevokedSerials(checkCtx)
	cancel()
	if err != nil {
		return
	}
	if len(serials) == 0 {
		return
	}
	revokedSet := make(map[string]struct{}, len(serials))
	for _, raw := range serials {
		if norm := normalizePeerCertSerial(raw); norm != "" {
			revokedSet[norm] = struct{}{}
		}
	}
	for _, info := range sessions {
		if info.PeerCertSerial == "" {
			continue
		}
		if _, revoked := revokedSet[info.PeerCertSerial]; revoked {
			s.handleRevocationNotification(info.PeerCertSerial)
		}
	}
}
