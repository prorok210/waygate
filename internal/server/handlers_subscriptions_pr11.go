package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const (
	maxBulkSubscriptionIDs = 200

	bulkActionAssignAccessGroup = "assign_access_group"
	bulkActionSetChains         = "set_chains"
	bulkActionExtendExpiryDays  = "extend_expiry_days"
	bulkActionResetTraffic      = "reset_traffic"
	bulkActionSetStatus         = "set_status"
)

type bulkSubscriptionsRequest struct {
	SubscriptionIDs []int64  `json:"subscription_ids"`
	Action          string   `json:"action"`
	AccessGroupID   *int64   `json:"access_group_id"`
	ChainIDs        *[]int64 `json:"chain_ids,omitempty"`
	ExtendDays      *int     `json:"extend_days,omitempty"`
	Status          *string  `json:"status,omitempty"`
}

// BulkSubscriptionsResponse is returned by POST /api/v1/subscriptions/bulk.
type BulkSubscriptionsResponse struct {
	Action          string  `json:"action"`
	UpdatedCount    int     `json:"updated_count"`
	SubscriptionIDs []int64 `json:"subscription_ids"`
}

// SubscriptionDeviceDTO describes a hashed HWID device binding observed for a subscription.
type SubscriptionDeviceDTO struct {
	ID          int64     `json:"id"`
	HWIDPrefix  string    `json:"hwid_prefix"`
	DeviceLabel string    `json:"device_label"`
	UserAgent   string    `json:"user_agent"`
	FirstSeenAt time.Time `json:"first_seen_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// SubscriptionDevicesResponse is returned by GET /api/v1/subscriptions/{id}/devices.
type SubscriptionDevicesResponse struct {
	Items      []SubscriptionDeviceDTO `json:"items"`
	MaxDevices int                     `json:"max_devices"`
	HWIDMode   string                  `json:"hwid_mode"`
}

type bulkOpSpec struct {
	ids       []int64
	action    string
	groupID   *int64
	chainIDs  []int64
	extendDay int
	status    string
}

func (s *Server) routeSubscriptionsBulk(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if requireJSONContentType(w, r) {
		return
	}
	var req bulkSubscriptionsRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	spec, err := s.parseAndValidateBulkRequest(r.Context(), &req)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	unlock := s.lockReconcile()
	defer unlock()

	_, chainUpdates, err := s.prepareBulkChainUpdates(r.Context(), spec)
	if err != nil {
		s.writeBulkUpdateError(r.Context(), w, err, "failed to prepare bulk update")
		return
	}

	now := s.now().UTC()
	mutateFn := buildBulkMutator(spec, now)
	updated, err := s.store.ApplySubscriptionsBulkUpdate(r.Context(), spec.ids, mutateFn, chainUpdates)
	if err != nil {
		s.writeBulkUpdateError(r.Context(), w, err, "failed to apply bulk update")
		return
	}

	for i := range updated {
		s.invalidateMirrorTokenCache(updated[i].SubToken)
	}
	s.publishClusterPendingUpdated()

	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "subscription.bulk", "subscription", spec.action, bulkSubscriptionAuditMeta(spec, len(updated)))
	writeJSON(w, http.StatusOK, BulkSubscriptionsResponse{
		Action:          spec.action,
		UpdatedCount:    len(updated),
		SubscriptionIDs: spec.ids,
	})
}

func (s *Server) writeBulkUpdateError(ctx context.Context, w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "one or more subscriptions or chains not found")
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid bulk subscription update")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "bulk subscription update conflicted")
	default:
		s.effectiveLogger().ErrorContext(ctx, "failed to apply bulk subscription update", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", fallback)
	}
}

func bulkSubscriptionAuditMeta(spec bulkOpSpec, updatedCount int) map[string]any {
	meta := map[string]any{
		"action":        spec.action,
		"updated_count": updatedCount,
		"ids":           spec.ids,
	}
	switch spec.action {
	case bulkActionAssignAccessGroup:
		if spec.groupID != nil {
			meta["access_group_id"] = *spec.groupID
		} else {
			meta["access_group_id"] = nil
		}
	case bulkActionSetChains:
		meta["chain_ids"] = spec.chainIDs
	case bulkActionExtendExpiryDays:
		meta["extend_days"] = spec.extendDay
	case bulkActionSetStatus:
		meta["status"] = spec.status
	}
	return meta
}

func (s *Server) parseAndValidateBulkRequest(ctx context.Context, body *bulkSubscriptionsRequest) (bulkOpSpec, error) {
	if body == nil {
		return bulkOpSpec{}, errors.New("request body is required")
	}
	ids, err := normalizeBulkSubscriptionIDs(body.SubscriptionIDs)
	if err != nil {
		return bulkOpSpec{}, err
	}
	spec := bulkOpSpec{ids: ids, action: body.Action}
	if err := s.applyBulkActionParams(ctx, body, &spec); err != nil {
		return bulkOpSpec{}, err
	}
	return spec, nil
}

func (s *Server) applyBulkActionParams(ctx context.Context, body *bulkSubscriptionsRequest, spec *bulkOpSpec) error {
	switch body.Action {
	case bulkActionAssignAccessGroup:
		if _, err := s.validateSubscriptionAccessGroupID(ctx, body.AccessGroupID); err != nil {
			return err
		}
		spec.groupID = body.AccessGroupID
	case bulkActionSetChains:
		if body.ChainIDs == nil {
			return errors.New("chain_ids is required for set_chains")
		}
		cids, _, err := s.validateExplicitChainIDs(ctx, *body.ChainIDs)
		if err != nil {
			return err
		}
		spec.chainIDs = cids
	case bulkActionExtendExpiryDays:
		if body.ExtendDays == nil || *body.ExtendDays < 1 || *body.ExtendDays > 3650 {
			return errors.New("extend_days must be between 1 and 3650")
		}
		spec.extendDay = *body.ExtendDays
	case bulkActionResetTraffic:
	case bulkActionSetStatus:
		return applyBulkStatusParam(body.Status, spec)
	default:
		return errors.New("unsupported bulk action")
	}
	return nil
}

func applyBulkStatusParam(raw *string, spec *bulkOpSpec) error {
	if raw == nil {
		return errors.New("status is required for set_status")
	}
	st := *raw
	if st != topology.UserStatusActive && st != topology.UserStatusDisabled {
		return errors.New("status must be active or disabled")
	}
	spec.status = st
	return nil
}

func normalizeBulkSubscriptionIDs(raw []int64) ([]int64, error) {
	if len(raw) == 0 {
		return nil, errors.New("subscription_ids must not be empty")
	}
	if len(raw) > maxBulkSubscriptionIDs {
		return nil, errors.New("subscription_ids must not exceed 200 items")
	}
	seen := make(map[int64]struct{}, len(raw))
	out := make([]int64, 0, len(raw))
	for _, id := range raw {
		if id <= 0 {
			return nil, errors.New("subscription_ids must contain positive integers")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

func (s *Server) prepareBulkChainUpdates(ctx context.Context, spec bulkOpSpec) ([]store.Subscription, []store.SubscriptionBindingsUpdate, error) {
	subs, err := s.store.GetSubscriptionsByIDs(ctx, spec.ids)
	if err != nil {
		return nil, nil, err
	}
	if len(subs) != len(spec.ids) {
		return nil, nil, store.ErrNotFound
	}
	if spec.action != bulkActionSetChains {
		return subs, nil, nil
	}
	chainByID, err := s.loadChainMapForSubscriptions(ctx, spec.chainIDs)
	if err != nil {
		return nil, nil, err
	}
	nodeByID, err := s.loadNodeMapForSubscriptions(ctx)
	if err != nil {
		return nil, nil, err
	}
	allExisting, err := s.store.ListAllSubscriptionChains(ctx)
	if err != nil {
		return nil, nil, err
	}
	bySub := make(map[int64][]store.SubscriptionChain)
	for _, sc := range allExisting {
		bySub[sc.SubscriptionID] = append(bySub[sc.SubscriptionID], sc)
	}
	updates := make([]store.SubscriptionBindingsUpdate, 0, len(subs))
	for i := range subs {
		bindings, err := allocateSubscriptionChainBindingsWithNodes(&subs[i], spec.chainIDs, chainByID, nodeByID, bySub[subs[i].ID])
		if err != nil {
			return nil, nil, err
		}
		updates = append(updates, store.SubscriptionBindingsUpdate{
			SubscriptionID: subs[i].ID,
			Bindings:       bindings,
		})
	}
	return subs, updates, nil
}

func buildBulkMutator(spec bulkOpSpec, now time.Time) func(*store.Subscription) {
	switch spec.action {
	case bulkActionAssignAccessGroup:
		return func(sub *store.Subscription) {
			if spec.groupID == nil {
				sub.AccessGroupID = nil
				return
			}
			v := *spec.groupID
			sub.AccessGroupID = &v
		}
	case bulkActionExtendExpiryDays:
		delta := time.Duration(spec.extendDay) * 24 * time.Hour
		return func(sub *store.Subscription) {
			base := now
			if sub.ExpireAt != nil && !sub.ExpireAt.IsZero() && sub.ExpireAt.After(now) {
				base = sub.ExpireAt.UTC()
			}
			next := base.Add(delta)
			sub.ExpireAt = &next
			if sub.Status != topology.UserStatusDisabled {
				sub.Status = reevaluateSubscriptionQuotaStatus(sub, now)
			}
		}
	case bulkActionResetTraffic:
		return func(sub *store.Subscription) {
			sub.TrafficUsedBytes = 0
			ts := now
			sub.LastResetAt = &ts
			if sub.Status != topology.UserStatusDisabled {
				sub.Status = reevaluateSubscriptionQuotaStatus(sub, now)
			}
		}
	case bulkActionSetStatus:
		return func(sub *store.Subscription) {
			if spec.status == topology.UserStatusDisabled {
				sub.Status = topology.UserStatusDisabled
				return
			}
			sub.Status = topology.UserStatusActive
			sub.Status = reevaluateSubscriptionQuotaStatus(sub, now)
		}
	default:
		return nil
	}
}

func (s *Server) routeSubscriptionDevices(w http.ResponseWriter, r *http.Request) {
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
	subRec, err := s.store.GetSubscriptionByID(r.Context(), subID)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	devices, err := s.store.ListSubscriptionDevices(r.Context(), subID)
	if err != nil {
		s.effectiveLogger().ErrorContext(r.Context(), "failed to list subscription devices", "subscription_id", subID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load subscription devices")
		return
	}
	items := make([]SubscriptionDeviceDTO, 0, len(devices))
	for _, d := range devices {
		items = append(items, SubscriptionDeviceDTO{
			ID:          d.ID,
			HWIDPrefix:  d.HWIDPrefix,
			DeviceLabel: d.DeviceLabel,
			UserAgent:   d.UserAgent,
			FirstSeenAt: d.FirstSeenAt,
			LastSeenAt:  d.LastSeenAt,
		})
	}
	mode := subRec.HWIDMode
	if mode == "" {
		mode = store.HWIDModeOff
	}
	writeJSON(w, http.StatusOK, SubscriptionDevicesResponse{
		Items:      items,
		MaxDevices: subRec.MaxDevices,
		HWIDMode:   mode,
	})
}

func (s *Server) routeSubscriptionDeviceByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	subID, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid subscription id")
		return
	}
	deviceID, err := parsePositiveID(r.PathValue("deviceId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid device id")
		return
	}
	if err := s.store.DeleteSubscriptionDevice(r.Context(), subID, deviceID); err != nil {
		writeStoreError(w, err, "device binding not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "subscription.device.delete", "subscription", strconv.FormatInt(subID, 10), map[string]any{
		"device_id": deviceID,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}
