package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/xray"
)

type createSubscriptionRequest struct {
	UserID               int64        `json:"user_id"`
	Name                 string       `json:"name"`
	Status               string       `json:"status"`
	TrafficLimitBytes    int64        `json:"traffic_limit_bytes"`
	TrafficResetStrategy string       `json:"traffic_reset_strategy"`
	ExpireAt             OptionalTime `json:"expire_at"`
	AssignedSlot         int          `json:"assigned_slot"`
	AllowDirect          *bool        `json:"allow_direct"`
	Note                 string       `json:"note"`
}

type patchSubscriptionRequest struct {
	Name                 *string      `json:"name"`
	Status               *string      `json:"status"`
	TrafficLimitBytes    *int64       `json:"traffic_limit_bytes"`
	TrafficResetStrategy *string      `json:"traffic_reset_strategy"`
	ExpireAt             OptionalTime `json:"expire_at"`
	AssignedSlot         *int         `json:"assigned_slot"`
	AllowDirect          *bool        `json:"allow_direct"`
	Note                 *string      `json:"note"`
	ResetTraffic         bool         `json:"reset_traffic"`
}

func (s *Server) routeSubscriptions(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListSubscriptions(w, r)
	case http.MethodPost:
		s.handleCreateSubscription(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	filter, err := parseSubscriptionListFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	subs, err := s.store.ListSubscriptions(r.Context(), filter)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	items := make([]SubscriptionDTO, 0, len(subs))
	for _, subRec := range subs {
		items = append(items, subscriptionToDTO(subRec, s.subPreviewer))
	}
	writeList(w, items)
}

func parseSubscriptionListFilter(r *http.Request) (store.SubscriptionFilter, error) {
	var filter store.SubscriptionFilter
	if rawUID := strings.TrimSpace(r.URL.Query().Get("user_id")); rawUID != "" {
		uid, err := parsePositiveID(rawUID)
		if err != nil {
			return store.SubscriptionFilter{}, errors.New("invalid user_id filter")
		}
		filter.UserID = &uid
	}
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		if !isValidSubscriptionStatus(status) {
			return store.SubscriptionFilter{}, errors.New("invalid status filter")
		}
		filter.Status = status
	}
	if rawSlot := strings.TrimSpace(r.URL.Query().Get("slot")); rawSlot != "" {
		slot, err := parseSlotParam(rawSlot)
		if err != nil {
			return store.SubscriptionFilter{}, errors.New("invalid slot filter")
		}
		filter.AssignedSlot = &slot
	}
	return filter, nil
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	var req createSubscriptionRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	if req.UserID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "user_id must be a positive integer")
		return
	}

	ctx := r.Context()
	owner, err := s.store.GetUserByID(ctx, req.UserID)
	if err != nil {
		writeStoreError(w, err, "user not found", "")
		return
	}

	subSpec, err := buildSubscriptionFromSpec(subscriptionSpec{
		Name:                 req.Name,
		Status:               req.Status,
		TrafficLimitBytes:    req.TrafficLimitBytes,
		TrafficResetStrategy: req.TrafficResetStrategy,
		ExpireAt:             req.ExpireAt,
		AssignedSlot:         req.AssignedSlot,
		AllowDirect:          req.AllowDirect,
		Note:                 req.Note,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	if err := s.populateSubscriptionCredentials(r, owner, subSpec); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if err := s.store.CreateSubscription(ctx, subSpec); err != nil {
		writeStoreError(w, err, "user not found", "subscription with this name already exists for user")
		return
	}

	created, err := s.store.GetSubscriptionByID(ctx, subSpec.ID)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}

	auditMeta := subscriptionAuditMeta(created)
	if isEffectiveActiveSubscription(created) {
		s.maybeSyncUsersLive(w, r, "subscription.create", created.ID, auditMeta)
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.create", "subscription", strconv.FormatInt(created.ID, 10), auditMeta)
	writeJSON(w, http.StatusCreated, subscriptionToDTO(*created, s.subPreviewer))
}

func (s *Server) populateSubscriptionCredentials(r *http.Request, owner *store.User, subSpec *store.Subscription) error {
	xrayEmail, err := clustersync.NextSubscriptionXrayEmail(r.Context(), s.store, owner.Username, subSpec.Name)
	if err != nil {
		return errors.New("failed to allocate xray_email")
	}
	vlessUUID, err := generateUUIDv4()
	if err != nil {
		return errors.New("failed to generate vless_uuid")
	}
	subToken, err := crypto.RandomToken(16)
	if err != nil {
		return errors.New("failed to generate sub_token")
	}
	subSpec.UserID = owner.ID
	subSpec.XrayEmail = xrayEmail
	subSpec.VLESSUUID = vlessUUID
	subSpec.SubToken = subToken
	return nil
}

func (s *Server) routeSubscriptionByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid subscription id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		subRec, err := s.store.GetSubscriptionByID(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, "subscription not found", "")
			return
		}
		writeJSON(w, http.StatusOK, subscriptionToDTO(*subRec, s.subPreviewer))
	case http.MethodPatch:
		s.handlePatchSubscription(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteSubscription(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handlePatchSubscription(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	var req patchSubscriptionRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	subRec, err := s.store.GetSubscriptionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	prev := *subRec

	if err := applyPatchSubscriptionFields(subRec, req, s.now().UTC()); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateSubscription(r.Context(), subRec); err != nil {
		writeStoreError(w, err, "subscription not found", "subscription with this name already exists for user")
		return
	}
	updated, err := s.store.GetSubscriptionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}

	auditMeta := subscriptionAuditMeta(updated)
	auditMeta["reset_traffic"] = req.ResetTraffic
	if subscriptionPatchAffectsLiveSync(prev, updated) {
		s.maybeSyncUsersLive(w, r, "subscription.update", updated.ID, auditMeta)
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "subscription.update", "subscription", strconv.FormatInt(updated.ID, 10), auditMeta)
	writeJSON(w, http.StatusOK, subscriptionToDTO(*updated, s.subPreviewer))
}

func applyPatchSubscriptionFields(subRec *store.Subscription, req patchSubscriptionRequest, now time.Time) error {
	if req.Name != nil {
		cleanName, err := validateSubscriptionName(*req.Name)
		if err != nil {
			return err
		}
		subRec.Name = cleanName
	}
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		if !isValidSubscriptionStatus(st) {
			return errors.New("invalid subscription status")
		}
		subRec.Status = st
	}
	if req.AssignedSlot != nil {
		if *req.AssignedSlot < 0 {
			return errors.New("assigned_slot must be >= 0")
		}
		subRec.AssignedSlot = *req.AssignedSlot
	}
	applyPtrValue(&subRec.AllowDirect, req.AllowDirect)
	if req.Note != nil {
		if len(*req.Note) > 512 || hasControlChars(*req.Note) {
			return errors.New("invalid note")
		}
		subRec.Note = strings.TrimSpace(*req.Note)
	}
	return applyPatchSubscriptionQuota(subRec, req, now)
}

func applyPatchSubscriptionQuota(subRec *store.Subscription, req patchSubscriptionRequest, now time.Time) error {
	if req.TrafficLimitBytes != nil {
		if *req.TrafficLimitBytes < 0 {
			return errors.New("traffic_limit_bytes must be >= 0")
		}
		subRec.TrafficLimitBytes = *req.TrafficLimitBytes
	}
	if req.TrafficResetStrategy != nil {
		strategy := strings.TrimSpace(*req.TrafficResetStrategy)
		if !isValidTrafficResetStrategy(strategy) {
			return errors.New("invalid traffic_reset_strategy")
		}
		subRec.TrafficResetStrategy = strategy
	}
	if req.ExpireAt.Set {
		subRec.ExpireAt = req.ExpireAt.Value
	}
	if req.ResetTraffic {
		subRec.TrafficUsedBytes = 0
		subRec.LastResetAt = &now
	}
	quotaOrExpiryChanged := req.TrafficLimitBytes != nil || req.ExpireAt.Set || req.ResetTraffic
	if quotaOrExpiryChanged && subRec.Status != xray.UserStatusDisabled {
		subRec.Status = reevaluateSubscriptionQuotaStatus(subRec, now)
	}
	return nil
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	existing, err := s.store.GetSubscriptionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	if err := s.store.DeleteSubscription(r.Context(), id); err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	auditMeta := map[string]any{
		"user_id":    existing.UserID,
		"xray_email": existing.XrayEmail,
	}
	if isEffectiveActiveSubscription(existing) {
		s.maybeSyncUsersLive(w, r, "subscription.delete", id, auditMeta)
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "subscription.delete", "subscription", strconv.FormatInt(id, 10), auditMeta)
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeSubscriptionRotateToken(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid subscription id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}

	newToken, err := crypto.RandomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate subscription token")
		return
	}
	if err := s.store.RotateSubscriptionToken(r.Context(), id, newToken); err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	subRec, err := s.store.GetSubscriptionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "subscription.rotate_token", "subscription", strconv.FormatInt(id, 10), map[string]any{
		"user_id":    subRec.UserID,
		"xray_email": subRec.XrayEmail,
	})
	writeJSON(w, http.StatusOK, subscriptionToDTO(*subRec, s.subPreviewer))
}

func (s *Server) routeSubscriptionLinks(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid subscription id")
		return
	}
	subRec, err := s.store.GetSubscriptionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}

	subURL := s.subPreviewer.BuildSubURL(subRec.SubToken)
	qrSVG, err := s.subPreviewer.RenderQRSVG(subURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to render subscription QR")
		return
	}

	sep := "?"
	if strings.Contains(subURL, "?") {
		sep = "&"
	}
	writeJSON(w, http.StatusOK, SubscriptionPreviewDTO{
		SubURL: subURL,
		Formats: SubscriptionFormatsDTO{
			VLESS:   subURL + sep + "format=vless",
			SingBox: subURL + sep + "format=singbox",
			Clash:   subURL + sep + "format=clash",
			HTML:    subURL + sep + "format=html",
			JSON:    subURL + sep + "format=json",
		},
		QRSVG: qrSVG,
	})
}

func isEffectiveActiveSubscription(subRec *store.Subscription) bool {
	if subRec == nil {
		return false
	}
	return subRec.UserStatus == xray.UserStatusActive && subRec.Status == xray.UserStatusActive
}

func subscriptionPatchAffectsLiveSync(prev store.Subscription, cur *store.Subscription) bool {
	wasEffective := isEffectiveActiveSubscription(&prev)
	isEffective := isEffectiveActiveSubscription(cur)
	if wasEffective != isEffective {
		return true
	}
	return isEffective && (prev.AssignedSlot != cur.AssignedSlot ||
		prev.VLESSUUID != cur.VLESSUUID ||
		prev.AllowDirect != cur.AllowDirect ||
		prev.XrayEmail != cur.XrayEmail)
}

func reevaluateSubscriptionQuotaStatus(s *store.Subscription, now time.Time) string {
	if s.Status == xray.UserStatusDisabled {
		return xray.UserStatusDisabled
	}
	if s.ExpireAt != nil && !s.ExpireAt.IsZero() && !now.Before(s.ExpireAt.UTC()) {
		return xray.UserStatusExpired
	}
	if s.TrafficLimitBytes > 0 && s.TrafficUsedBytes >= s.TrafficLimitBytes {
		return xray.UserStatusLimited
	}
	return xray.UserStatusActive
}

func subscriptionAuditMeta(s *store.Subscription) map[string]any {
	return map[string]any{
		"user_id":       s.UserID,
		"name":          s.Name,
		"xray_email":    s.XrayEmail,
		"status":        s.Status,
		"assigned_slot": s.AssignedSlot,
		"allow_direct":  s.AllowDirect,
	}
}
