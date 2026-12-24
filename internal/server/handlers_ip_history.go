package server

import (
	"net/http"
	"time"

	"github.com/prorok210/waygate/internal/store"
)

// SubscriptionIPHistoryEntryDTO represents a persisted client IP history record for a subscription.
type SubscriptionIPHistoryEntryDTO struct {
	ID               int64     `json:"id"`
	SubscriptionID   int64     `json:"subscription_id"`
	SubscriptionName string    `json:"subscription_name"`
	IP               string    `json:"ip"`
	LastNodeID       *int64    `json:"last_node_id,omitempty"`
	LastNodeName     string    `json:"last_node_name,omitempty"`
	FirstSeenAt      time.Time `json:"first_seen_at"`
	LastSeenAt       time.Time `json:"last_seen_at"`
	SeenCount        int64     `json:"seen_count"`
	Online           bool      `json:"online"`
}

type multiOnlineIPSnapshotter interface {
	SnapshotOnlineIPs() map[string][]string
}

func (s *Server) snapshotOnlineIPSetByEmail() map[string]map[string]struct{} {
	if s.connectedIPs == nil {
		return nil
	}
	if multi, ok := s.connectedIPs.(multiOnlineIPSnapshotter); ok {
		raw := multi.SnapshotOnlineIPs()
		if len(raw) == 0 {
			return nil
		}
		out := make(map[string]map[string]struct{}, len(raw))
		for email, ips := range raw {
			if len(ips) == 0 {
				continue
			}
			set := make(map[string]struct{}, len(ips))
			for _, ip := range ips {
				set[ip] = struct{}{}
			}
			out[email] = set
		}
		return out
	}
	raw := s.connectedIPs.SnapshotConnectedIPs()
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]map[string]struct{}, len(raw))
	for email, ip := range raw {
		if ip == "" {
			continue
		}
		out[email] = map[string]struct{}{ip: {}}
	}
	return out
}

func (s *Server) routeSubscriptionIPHistory(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	subID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid subscription id")
		return
	}
	limit, offset, ok := parseIPHistoryPagination(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetSubscriptionByID(r.Context(), subID); err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	entries, total, err := s.store.ListSubscriptionIPHistory(r.Context(), subID, limit, offset)
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "failed to list subscription ip history", "subscription_id", subID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load subscription ip history")
		return
	}
	writePagedList(w, s.mapIPHistoryDTOs(entries), total)
}

func (s *Server) routeUserIPHistory(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	userID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid user id")
		return
	}
	limit, offset, ok := parseIPHistoryPagination(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetUserByID(r.Context(), userID); err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}
	entries, total, err := s.store.ListUserIPHistory(r.Context(), userID, limit, offset)
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "failed to list user ip history", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load user ip history")
		return
	}
	writePagedList(w, s.mapIPHistoryDTOs(entries), total)
}

func parseIPHistoryPagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	query := r.URL.Query()
	limit, err := parseOptionalBoundedLimit(query.Get("limit"), store.MaxIPHistoryPageLimit)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return 0, 0, false
	}
	offset, err := parseNonNegativeInt(query.Get("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "offset must be >= 0")
		return 0, 0, false
	}
	return limit, offset, true
}

func (s *Server) mapIPHistoryDTOs(entries []store.SubscriptionIPHistoryEntry) []SubscriptionIPHistoryEntryDTO {
	onlineByEmail := s.snapshotOnlineIPSetByEmail()
	items := make([]SubscriptionIPHistoryEntryDTO, 0, len(entries))
	for _, e := range entries {
		online := false
		if ipSet := onlineByEmail[e.XrayEmail]; len(ipSet) > 0 {
			_, online = ipSet[e.IP]
		}
		items = append(items, SubscriptionIPHistoryEntryDTO{
			ID:               e.ID,
			SubscriptionID:   e.SubscriptionID,
			SubscriptionName: e.SubscriptionName,
			IP:               e.IP,
			LastNodeID:       e.LastNodeID,
			LastNodeName:     e.LastNodeName,
			FirstSeenAt:      e.FirstSeenAt,
			LastSeenAt:       e.LastSeenAt,
			SeenCount:        e.SeenCount,
			Online:           online,
		})
	}
	return items
}
