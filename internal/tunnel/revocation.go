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
	if s.listRevokedSerials != nil {
		s.seedRevocationWatermark(runCtx)
	}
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

func (s *Server) seedRevocationWatermark(ctx context.Context) {
	checkCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
	serials, err := s.listRevokedSerials(checkCtx)
	cancel()
	if err != nil {
		return
	}
	s.revocationMu.Lock()
	if s.seenRevokedSerials == nil {
		s.seenRevokedSerials = make(map[string]struct{}, len(serials))
	}
	for _, raw := range serials {
		if norm := normalizePeerCertSerial(raw); norm != "" {
			s.seenRevokedSerials[norm] = struct{}{}
		}
	}
	s.revocationMu.Unlock()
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

func (s *Server) closeSessionsByCertSerial(norm string) {
	closed := s.registry.CloseByCertSerial(norm)
	if closed > 0 {
		s.logger.Warn("reverse tunnel closed by live certificate revocation",
			"cert_serial", norm,
			"sessions_closed", closed,
		)
	}
}

func (s *Server) handleRevocationNotification(serialHex string) {
	norm := normalizePeerCertSerial(serialHex)
	if norm == "" {
		return
	}
	s.revocationMu.Lock()
	if s.seenRevokedSerials == nil {
		s.seenRevokedSerials = make(map[string]struct{})
	}
	s.seenRevokedSerials[norm] = struct{}{}
	s.revocationMu.Unlock()

	s.closeSessionsByCertSerial(norm)
	if s.onCertRevoked != nil {
		s.onCertRevoked(norm)
	}
}

func (s *Server) enforceRevocations(ctx context.Context) {
	if s.listRevokedSerials != nil {
		s.enforceRevocationsFromList(ctx)
		return
	}
	if s.isCertRevoked == nil {
		return
	}
	sessions := s.registry.ListSessions()
	if len(sessions) == 0 {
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

func (s *Server) enforceRevocationsFromList(ctx context.Context) {
	checkCtx, cancel := context.WithTimeout(ctx, s.handshakeTimeout)
	serials, err := s.listRevokedSerials(checkCtx)
	cancel()
	if err != nil || len(serials) == 0 {
		return
	}

	revokedSet := make(map[string]struct{}, len(serials))
	var newlyRevoked []string
	s.revocationMu.Lock()
	if s.seenRevokedSerials == nil {
		s.seenRevokedSerials = make(map[string]struct{}, len(serials))
	}
	for _, raw := range serials {
		norm := normalizePeerCertSerial(raw)
		if norm == "" {
			continue
		}
		revokedSet[norm] = struct{}{}
		if _, seen := s.seenRevokedSerials[norm]; !seen {
			s.seenRevokedSerials[norm] = struct{}{}
			newlyRevoked = append(newlyRevoked, norm)
		}
	}
	s.revocationMu.Unlock()

	for _, info := range s.registry.ListSessions() {
		if info.PeerCertSerial == "" {
			continue
		}
		if _, revoked := revokedSet[info.PeerCertSerial]; revoked {
			s.closeSessionsByCertSerial(info.PeerCertSerial)
		}
	}
	for _, norm := range newlyRevoked {
		s.closeSessionsByCertSerial(norm)
		if s.onCertRevoked != nil {
			s.onCertRevoked(norm)
		}
	}
}
