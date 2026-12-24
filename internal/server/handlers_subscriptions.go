package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
	"github.com/prorok210/waygate/internal/topology"
	"github.com/prorok210/waygate/internal/webhooks"
)

type createSubscriptionRequest struct {
	UserID               int64        `json:"user_id"`
	AccessGroupID        *int64       `json:"access_group_id"`
	Name                 string       `json:"name"`
	Status               string       `json:"status"`
	TrafficLimitBytes    int64        `json:"traffic_limit_bytes"`
	TrafficResetStrategy string       `json:"traffic_reset_strategy"`
	MaxDevices           int          `json:"max_devices"`
	HWIDMode             string       `json:"hwid_mode"`
	ExpireAt             OptionalTime `json:"expire_at"`
	ChainIDs             []int64      `json:"chain_ids"`
	Note                 string       `json:"note"`
}

type patchSubscriptionRequest struct {
	AccessGroupID        OptionalInt64 `json:"access_group_id"`
	Name                 *string       `json:"name"`
	Status               *string       `json:"status"`
	TrafficLimitBytes    *int64        `json:"traffic_limit_bytes"`
	TrafficResetStrategy *string       `json:"traffic_reset_strategy"`
	MaxDevices           *int          `json:"max_devices"`
	HWIDMode             *string       `json:"hwid_mode"`
	ExpireAt             OptionalTime  `json:"expire_at"`
	ChainIDs             *[]int64      `json:"chain_ids"`
	Note                 *string       `json:"note"`
	ResetTraffic         bool          `json:"reset_traffic"`
}

type rotateSubscriptionTokenRequest struct {
	RotateCredentials *bool `json:"rotate_credentials"`
}

func (s *Server) invalidateMirrorTokenCache(token string) {
	if token == "" || s == nil || s.mirrors == nil {
		return
	}
	if inv, ok := s.mirrors.(MirrorCacheInvalidator); ok {
		inv.InvalidateTokenCache(token)
	}
}

func (s *Server) routeSubscriptions(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.handleListSubscriptions(w, r, ac)
	case http.MethodPost:
		s.handleCreateSubscription(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	filter, err := parseSubscriptionListFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	subs, total, err := s.store.ListSubscriptionsPage(r.Context(), filter)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	items, err := s.hydrateSubscriptionDTOs(r.Context(), subs)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	if !auth.RoleAtLeast(ac.Admin.Role, auth.RoleOperator) {
		for i := range items {
			items[i] = maskSubscriptionDTOForViewer(items[i])
		}
	}
	writePagedList(w, items, total)
}

func parseSubscriptionListFilter(r *http.Request) (store.SubscriptionFilter, error) {
	query := r.URL.Query()
	var filter store.SubscriptionFilter
	if rawUID := strings.TrimSpace(query.Get("user_id")); rawUID != "" {
		uid, err := parsePositiveID(rawUID)
		if err != nil {
			return store.SubscriptionFilter{}, errors.New("invalid user_id filter")
		}
		filter.UserID = &uid
	}
	if status := strings.TrimSpace(query.Get("status")); status != "" {
		if !isValidSubscriptionStatus(status) {
			return store.SubscriptionFilter{}, errors.New("invalid status filter")
		}
		filter.Status = status
	}
	limit, err := parseOptionalBoundedLimit(query.Get("limit"), maxPagedListLimit)
	if err != nil {
		return store.SubscriptionFilter{}, err
	}
	offset, err := parseNonNegativeInt(query.Get("offset"))
	if err != nil {
		return store.SubscriptionFilter{}, errors.New("offset must be >= 0")
	}
	filter.Limit = limit
	filter.Offset = offset
	filter.Query = strings.TrimSpace(query.Get("q"))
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

	subSpec, err := s.buildCreateSubscriptionSpec(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	var (
		explicitChainIDs []int64
		chainByID        map[int64]store.Chain
	)
	if req.ChainIDs != nil {
		explicitChainIDs, chainByID, err = s.validateExplicitChainIDs(ctx, req.ChainIDs)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}

	if err := s.populateSubscriptionCredentials(r, owner, subSpec); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if err := s.store.CreateSubscription(ctx, subSpec); err != nil {
		writeStoreError(w, err, "user not found", "subscription with this name already exists for user")
		return
	}

	if req.ChainIDs != nil {
		if err := s.applyExplicitSubscriptionChains(ctx, subSpec, explicitChainIDs, chainByID); err != nil {
			writeStoreError(w, err, "subscription not found", "")
			return
		}
	}

	created, err := s.store.GetSubscriptionByID(ctx, subSpec.ID)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	dto, err := s.hydrateSubscriptionDTO(ctx, *created)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	auditMeta := subscriptionAuditMeta(created)
	if req.ChainIDs != nil {
		auditMeta["chain_ids"] = explicitChainIDs
	}
	s.notifyTopologyChanged()
	if isEffectiveActiveSubscription(created) {
		s.maybeSyncUsersLive(w, r, "subscription.create", created.ID, auditMeta)
	}
	s.emitWebhookEvent(webhooks.EventSubscriptionCreated, map[string]any{
		"subscription_id": created.ID,
		"user_id":         created.UserID,
		"name":            created.Name,
		"xray_email":      created.XrayEmail,
		"status":          created.Status,
	})
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.create", "subscription", strconv.FormatInt(created.ID, 10), auditMeta)
	writeJSON(w, http.StatusCreated, dto)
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
		dto, err := s.hydrateSubscriptionDTO(r.Context(), *subRec)
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		if !auth.RoleAtLeast(ac.Admin.Role, auth.RoleOperator) {
			dto = maskSubscriptionDTOForViewer(dto)
		}
		writeJSON(w, http.StatusOK, dto)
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
	ctx := r.Context()
	subRec, err := s.store.GetSubscriptionByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	prev := *subRec

	explicitChainIDs, chainByID, ok := s.validatePatchChainIDs(ctx, w, req.ChainIDs)
	if !ok {
		return
	}
	if err := s.applyPatchAccessAndHWID(ctx, subRec, req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	if err := applyPatchSubscriptionFields(subRec, req, s.now().UTC()); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := s.store.UpdateSubscription(ctx, subRec); err != nil {
		writeStoreError(w, err, "subscription not found", "subscription with this name already exists for user")
		return
	}

	bindingsChanged, ok := s.updateSubscriptionBindingsOnPatch(ctx, w, subRec, req, explicitChainIDs, chainByID)
	if !ok {
		return
	}

	updated, err := s.store.GetSubscriptionByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	dto, err := s.hydrateSubscriptionDTO(ctx, *updated)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}

	auditMeta := subscriptionAuditMeta(updated)
	auditMeta["reset_traffic"] = req.ResetTraffic
	if req.ChainIDs != nil {
		auditMeta["chain_ids"] = explicitChainIDs
	}
	if shouldInvalidateMirrorOnPatch(prev, updated, bindingsChanged) {
		s.invalidateMirrorTokenCache(updated.SubToken)
	}
	s.notifyTopologyChanged()
	if subscriptionPatchAffectsLiveSync(prev, updated) || (bindingsChanged && isEffectiveActiveSubscription(updated)) {
		s.maybeSyncUsersLive(w, r, "subscription.update", updated.ID, auditMeta)
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.update", "subscription", strconv.FormatInt(updated.ID, 10), auditMeta)
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) validatePatchChainIDs(
	ctx context.Context,
	w http.ResponseWriter,
	chainIDs *[]int64,
) ([]int64, map[int64]store.Chain, bool) {
	if chainIDs == nil {
		return nil, nil, true
	}
	if *chainIDs == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "chain_ids must be an array")
		return nil, nil, false
	}
	ids, byID, err := s.validateExplicitChainIDs(ctx, *chainIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return nil, nil, false
	}
	return ids, byID, true
}

func (s *Server) updateSubscriptionBindingsOnPatch(
	ctx context.Context,
	w http.ResponseWriter,
	subRec *store.Subscription,
	req patchSubscriptionRequest,
	explicitChainIDs []int64,
	chainByID map[int64]store.Chain,
) (bool, bool) {
	if req.ChainIDs != nil {
		changed, err := s.syncExplicitSubscriptionChains(ctx, subRec, explicitChainIDs, chainByID)
		if err != nil {
			writeStoreError(w, err, "subscription not found", "")
			return false, false
		}
		return changed, true
	}
	return false, true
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
	if req.Note != nil {
		note, err := validateOptionalText(*req.Note, 512, "note")
		if err != nil {
			return err
		}
		subRec.Note = note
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
	if quotaOrExpiryChanged && subRec.Status != topology.UserStatusDisabled {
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
	s.invalidateMirrorTokenCache(existing.SubToken)
	s.notifyTopologyChanged()
	if isEffectiveActiveSubscription(existing) {
		s.maybeSyncUsersLive(w, r, "subscription.delete", id, auditMeta)
	}
	s.emitWebhookEvent(webhooks.EventSubscriptionDeleted, map[string]any{
		"subscription_id": id,
		"user_id":         existing.UserID,
		"name":            existing.Name,
		"xray_email":      existing.XrayEmail,
	})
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
	var req rotateSubscriptionTokenRequest
	if err := decodeStrictJSON(w, r, &req, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	rotateCredentials := true
	if req.RotateCredentials != nil {
		rotateCredentials = *req.RotateCredentials
	}

	ctx := r.Context()
	oldToken, err := s.executeSubscriptionTokenRotation(ctx, id, rotateCredentials)
	if err != nil {
		if errors.Is(err, errRotateCryptoGen) {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		writeStoreError(w, err, "subscription not found", "")
		return
	}

	subRec, err := s.store.GetSubscriptionByID(ctx, id)
	if err != nil {
		writeStoreError(w, err, "subscription not found", "")
		return
	}
	dto, err := s.hydrateSubscriptionDTO(ctx, *subRec)
	if err != nil {
		writeStoreError(w, err, "", "")
		return
	}
	auditMeta := map[string]any{
		"user_id":            subRec.UserID,
		"xray_email":         subRec.XrayEmail,
		"rotate_credentials": rotateCredentials,
	}
	s.invalidateMirrorTokenCache(oldToken)
	s.notifyTopologyChanged()
	if rotateCredentials && isEffectiveActiveSubscription(subRec) {
		s.maybeSyncUsersLive(w, r, "subscription.rotate_token", id, auditMeta)
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.rotate_token", "subscription", strconv.FormatInt(id, 10), auditMeta)
	writeJSON(w, http.StatusOK, dto)
}

var errRotateCryptoGen = errors.New("failed to generate subscription rotation secret")

func (s *Server) executeSubscriptionTokenRotation(ctx context.Context, id int64, rotateCredentials bool) (string, error) {
	newToken, err := crypto.RandomToken(16)
	if err != nil {
		return "", errRotateCryptoGen
	}
	if rotateCredentials {
		newVLESSUUID, uuidErr := generateUUIDv4()
		if uuidErr != nil {
			return "", errRotateCryptoGen
		}
		unlock := s.lockReconcile()
		defer unlock()
		preferred, prefErr := s.planRotatedChainUUIDs(ctx, id, newVLESSUUID)
		if prefErr != nil {
			return "", prefErr
		}
		return s.store.RotateSubscriptionCredentials(ctx, id, newToken, newVLESSUUID, preferred, generateUUIDv4)
	}
	existing, getErr := s.store.GetSubscriptionByID(ctx, id)
	if getErr != nil {
		return "", getErr
	}
	if err := s.store.RotateSubscriptionToken(ctx, id, newToken); err != nil {
		return "", err
	}
	return existing.SubToken, nil
}

func (s *Server) planRotatedChainUUIDs(ctx context.Context, subID int64, newVLESSUUID string) (map[int64]string, error) {
	existingChains, err := s.store.ListSubscriptionChains(ctx, subID)
	if err != nil || len(existingChains) == 0 {
		return nil, err
	}
	orderedIDs := make([]int64, 0, len(existingChains))
	for _, sc := range existingChains {
		orderedIDs = append(orderedIDs, sc.ChainID)
	}
	chainByID, err := s.loadChainMapForSubscriptions(ctx, orderedIDs)
	if err != nil {
		return nil, err
	}
	nodeByID, err := s.loadNodeMapForSubscriptions(ctx)
	if err != nil {
		return nil, err
	}
	reallocated, err := allocateSubscriptionChainBindingsWithNodes(
		&store.Subscription{ID: subID, VLESSUUID: newVLESSUUID},
		orderedIDs,
		chainByID,
		nodeByID,
		nil,
	)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(reallocated))
	for _, b := range reallocated {
		out[b.ChainID] = b.ClientUUID
	}
	return out, nil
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

	mirrors := make([]SubscriptionMirrorPreviewDTO, 0)
	if mp, ok := s.subPreviewer.(SubMirrorPreviewer); ok {
		for _, m := range mp.BuildSubMirrors(subRec.SubToken) {
			mQR, mErr := s.subPreviewer.RenderQRSVG(m.SubURL)
			if mErr != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "failed to render mirror subscription QR")
				return
			}
			mirrors = append(mirrors, SubscriptionMirrorPreviewDTO{
				BaseURL: m.BaseURL,
				SubURL:  m.SubURL,
				Formats: buildSubscriptionFormatsDTO(m.SubURL),
				QRSVG:   mQR,
			})
		}
	}

	writeJSON(w, http.StatusOK, SubscriptionPreviewDTO{
		SubURL:  subURL,
		Formats: buildSubscriptionFormatsDTO(subURL),
		QRSVG:   qrSVG,
		Mirrors: mirrors,
	})
}

func buildSubscriptionFormatsDTO(subURL string) SubscriptionFormatsDTO {
	sep := "?"
	if strings.Contains(subURL, "?") {
		sep = "&"
	}
	return SubscriptionFormatsDTO{
		VLESS:   subURL + sep + "format=vless",
		SingBox: subURL + sep + "format=singbox",
		Clash:   subURL + sep + "format=clash",
		HTML:    subURL + sep + "format=html",
		JSON:    subURL + sep + "format=json",
	}
}

func isEffectiveActiveSubscription(subRec *store.Subscription) bool {
	if subRec == nil {
		return false
	}
	return subRec.UserStatus == topology.UserStatusActive && subRec.Status == topology.UserStatusActive
}

func subscriptionPatchAffectsLiveSync(prev store.Subscription, cur *store.Subscription) bool {
	wasEffective := isEffectiveActiveSubscription(&prev)
	isEffective := isEffectiveActiveSubscription(cur)
	if wasEffective != isEffective {
		return true
	}
	return isEffective && (prev.VLESSUUID != cur.VLESSUUID ||
		prev.XrayEmail != cur.XrayEmail ||
		!int64PtrEqual(prev.AccessGroupID, cur.AccessGroupID))
}

func shouldInvalidateMirrorOnPatch(prev store.Subscription, updated *store.Subscription, bindingsChanged bool) bool {
	return !isEffectiveActiveSubscription(updated) ||
		bindingsChanged ||
		!int64PtrEqual(prev.AccessGroupID, updated.AccessGroupID) ||
		prev.HWIDMode != updated.HWIDMode ||
		prev.MaxDevices != updated.MaxDevices
}

func int64PtrEqual(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func reevaluateSubscriptionQuotaStatus(s *store.Subscription, now time.Time) string {
	if s.Status == topology.UserStatusDisabled {
		return topology.UserStatusDisabled
	}
	if s.ExpireAt != nil && !s.ExpireAt.IsZero() && !now.Before(s.ExpireAt.UTC()) {
		return topology.UserStatusExpired
	}
	if s.TrafficLimitBytes > 0 && s.TrafficUsedBytes >= s.TrafficLimitBytes {
		return topology.UserStatusLimited
	}
	return topology.UserStatusActive
}

func subscriptionAuditMeta(s *store.Subscription) map[string]any {
	meta := map[string]any{
		"user_id":     s.UserID,
		"name":        s.Name,
		"xray_email":  s.XrayEmail,
		"status":      s.Status,
		"max_devices": s.MaxDevices,
		"hwid_mode":   s.HWIDMode,
	}
	if s.AccessGroupID != nil {
		meta["access_group_id"] = *s.AccessGroupID
	} else {
		meta["access_group_id"] = nil
	}
	return meta
}

func (s *Server) validateExplicitChainIDs(ctx context.Context, rawIDs []int64) ([]int64, map[int64]store.Chain, error) {
	seen := make(map[int64]bool, len(rawIDs))
	ordered := make([]int64, 0, len(rawIDs))
	for _, cid := range rawIDs {
		if cid <= 0 {
			return nil, nil, errors.New("chain_ids must contain positive integers")
		}
		if seen[cid] {
			return nil, nil, errors.New("chain_ids must not contain duplicates")
		}
		seen[cid] = true
		ordered = append(ordered, cid)
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[int64]store.Chain, len(chains))
	for _, c := range chains {
		byID[c.ID] = c
	}
	for _, cid := range ordered {
		if _, ok := byID[cid]; !ok {
			return nil, nil, errors.New("chain_ids references unknown chain")
		}
	}
	return ordered, byID, nil
}

func (s *Server) applyExplicitSubscriptionChains(ctx context.Context, sub *store.Subscription, orderedIDs []int64, _ map[int64]store.Chain) error {
	unlock := s.lockReconcile()
	defer unlock()

	chainByID, err := s.loadChainMapForSubscriptions(ctx, orderedIDs)
	if err != nil {
		return err
	}
	nodeByID, err := s.loadNodeMapForSubscriptions(ctx)
	if err != nil {
		return err
	}
	bindings, err := allocateSubscriptionChainBindingsWithNodes(sub, orderedIDs, chainByID, nodeByID, nil)
	if err != nil {
		return err
	}
	return s.store.SetSubscriptionChains(ctx, sub.ID, bindings)
}

func (s *Server) syncExplicitSubscriptionChains(ctx context.Context, sub *store.Subscription, orderedIDs []int64, _ map[int64]store.Chain) (bool, error) {
	unlock := s.lockReconcile()
	defer unlock()

	existing, err := s.store.ListSubscriptionChains(ctx, sub.ID)
	if err != nil {
		return false, err
	}
	chainByID, err := s.loadChainMapForSubscriptions(ctx, orderedIDs)
	if err != nil {
		return false, err
	}
	nodeByID, err := s.loadNodeMapForSubscriptions(ctx)
	if err != nil {
		return false, err
	}
	next, err := allocateSubscriptionChainBindingsWithNodes(sub, orderedIDs, chainByID, nodeByID, existing)
	if err != nil {
		return false, err
	}
	if subscriptionBindingsEqual(existing, next) {
		return false, nil
	}
	if err := s.store.SetSubscriptionChains(ctx, sub.ID, next); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Server) loadChainMapForSubscriptions(ctx context.Context, orderedIDs []int64) (map[int64]store.Chain, error) {
	if len(orderedIDs) == 0 {
		return nil, nil
	}
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]store.Chain, len(chains))
	for _, c := range chains {
		byID[c.ID] = c
	}
	for _, cid := range orderedIDs {
		if _, ok := byID[cid]; !ok {
			return nil, store.ErrNotFound
		}
	}
	return byID, nil
}

func (s *Server) loadNodeMapForSubscriptions(ctx context.Context) (map[int64]store.Node, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	nodes, err := s.store.ListNodes(ctx, store.NodeFilter{})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]store.Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out, nil
}

type entryPortKey struct {
	nodeID int64
	bucket string
}

func chainEntryPortKey(c store.Chain, nodeByID map[int64]store.Node) (entryPortKey, bool) {
	termNodeID := resolveChainTerminatingNodeID(c.Hops, nodeByID)
	if termNodeID <= 0 {
		if len(c.Hops) == 0 || !c.Hops[0].IsNode() || c.Hops[0].NodeID == nil {
			return entryPortKey{}, false
		}
		termNodeID = *c.Hops[0].NodeID
	}
	if tag := strings.TrimSpace(c.ClientInboundTag); tag != "" {
		return entryPortKey{nodeID: termNodeID, bucket: "tag:" + tag}, true
	}
	port := c.EntryPort
	if port == 0 {
		port = topology.DefaultPublicPort
	}
	return entryPortKey{nodeID: termNodeID, bucket: "port:" + strconv.Itoa(port)}, true
}

type entryPortTracker map[entryPortKey]map[string]bool

func (t entryPortTracker) isUsed(k entryPortKey, uuid string) bool {
	return t[k][uuid]
}

func (t entryPortTracker) markUsed(k entryPortKey, uuid string) {
	if t[k] == nil {
		t[k] = make(map[string]bool)
	}
	t[k][uuid] = true
}

func allocateSubscriptionChainBindingsWithNodes(
	sub *store.Subscription,
	orderedIDs []int64,
	chainByID map[int64]store.Chain,
	nodeByID map[int64]store.Node,
	existing []store.SubscriptionChain,
) ([]store.SubscriptionChain, error) {
	existingByChain := indexBindingsByChain(existing)
	tracker := make(entryPortTracker)
	assignedUUID := preserveExistingChainUUIDs(orderedIDs, chainByID, nodeByID, existingByChain, tracker)

	out := make([]store.SubscriptionChain, 0, len(orderedIDs))
	for _, cid := range orderedIDs {
		uuid, err := allocateOrReuseBindingUUID(sub.VLESSUUID, cid, chainByID[cid], nodeByID, assignedUUID, tracker)
		if err != nil {
			return nil, err
		}
		out = append(out, store.SubscriptionChain{
			SubscriptionID: sub.ID,
			ChainID:        cid,
			ClientUUID:     uuid,
		})
	}
	return out, nil
}

func indexBindingsByChain(existing []store.SubscriptionChain) map[int64]store.SubscriptionChain {
	out := make(map[int64]store.SubscriptionChain, len(existing))
	for _, sc := range existing {
		out[sc.ChainID] = sc
	}
	return out
}

func preserveExistingChainUUIDs(
	orderedIDs []int64,
	chainByID map[int64]store.Chain,
	nodeByID map[int64]store.Node,
	existingByChain map[int64]store.SubscriptionChain,
	tracker entryPortTracker,
) map[int64]string {
	assigned := make(map[int64]string, len(orderedIDs))
	for _, cid := range orderedIDs {
		prev, ok := existingByChain[cid]
		if !ok || strings.TrimSpace(prev.ClientUUID) == "" {
			continue
		}
		k, hasKey := chainEntryPortKey(chainByID[cid], nodeByID)
		if hasKey && tracker.isUsed(k, prev.ClientUUID) {
			continue
		}
		assigned[cid] = prev.ClientUUID
		if hasKey {
			tracker.markUsed(k, prev.ClientUUID)
		}
	}
	return assigned
}

func allocateOrReuseBindingUUID(
	defaultUUID string,
	chainID int64,
	chain store.Chain,
	nodeByID map[int64]store.Node,
	assigned map[int64]string,
	tracker entryPortTracker,
) (string, error) {
	if uuid, ok := assigned[chainID]; ok {
		return uuid, nil
	}
	k, hasKey := chainEntryPortKey(chain, nodeByID)
	uuid := defaultUUID
	if uuid == "" || (hasKey && tracker.isUsed(k, uuid)) {
		fresh, err := generateUUIDv4()
		if err != nil {
			return "", err
		}
		uuid = fresh
	}
	if hasKey {
		tracker.markUsed(k, uuid)
	}
	return uuid, nil
}

func subscriptionBindingsEqual(a, b []store.SubscriptionChain) bool {
	if len(a) != len(b) {
		return false
	}
	mapA := make(map[int64]string, len(a))
	for _, sc := range a {
		mapA[sc.ChainID] = sc.ClientUUID
	}
	for _, sc := range b {
		if uuid, ok := mapA[sc.ChainID]; !ok || uuid != sc.ClientUUID {
			return false
		}
	}
	return true
}

func (s *Server) hydrateSubscriptionDTO(ctx context.Context, subRec store.Subscription) (SubscriptionDTO, error) {
	items, err := s.hydrateSubscriptionDTOs(ctx, []store.Subscription{subRec})
	if err != nil {
		return SubscriptionDTO{}, err
	}
	return items[0], nil
}

func (s *Server) buildCreateSubscriptionSpec(ctx context.Context, req createSubscriptionRequest) (*store.Subscription, error) {
	group, err := s.validateSubscriptionAccessGroupID(ctx, req.AccessGroupID)
	if err != nil {
		return nil, err
	}
	limitBytes := req.TrafficLimitBytes
	strategy := req.TrafficResetStrategy
	if group != nil {
		if limitBytes == 0 && group.DefaultTrafficLimitBytes > 0 {
			limitBytes = group.DefaultTrafficLimitBytes
		}
		if strings.TrimSpace(strategy) == "" && group.DefaultResetStrategy != "" {
			strategy = group.DefaultResetStrategy
		}
	}
	subSpec, err := buildSubscriptionFromSpec(subscriptionSpec{
		Name:                 req.Name,
		Status:               req.Status,
		TrafficLimitBytes:    limitBytes,
		TrafficResetStrategy: strategy,
		ExpireAt:             req.ExpireAt,
		Note:                 req.Note,
	})
	if err != nil {
		return nil, err
	}
	if req.MaxDevices < 0 {
		return nil, errors.New("max_devices must be >= 0")
	}
	hwidMode := strings.ToLower(strings.TrimSpace(req.HWIDMode))
	if hwidMode == "" {
		hwidMode = store.HWIDModeOff
	}
	if !store.ValidHWIDMode(hwidMode) {
		return nil, errors.New("invalid hwid_mode")
	}
	subSpec.AccessGroupID = req.AccessGroupID
	subSpec.MaxDevices = req.MaxDevices
	subSpec.HWIDMode = hwidMode
	return subSpec, nil
}

func (s *Server) applyPatchAccessAndHWID(ctx context.Context, subRec *store.Subscription, req patchSubscriptionRequest) error {
	if req.AccessGroupID.Set {
		if _, err := s.validateSubscriptionAccessGroupID(ctx, req.AccessGroupID.Value); err != nil {
			return err
		}
		subRec.AccessGroupID = req.AccessGroupID.Value
	}
	if req.MaxDevices != nil {
		if *req.MaxDevices < 0 {
			return errors.New("max_devices must be >= 0")
		}
		subRec.MaxDevices = *req.MaxDevices
	}
	if req.HWIDMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*req.HWIDMode))
		if !store.ValidHWIDMode(mode) {
			return errors.New("invalid hwid_mode")
		}
		subRec.HWIDMode = mode
	}
	return nil
}

type subscriptionHydrationMaps struct {
	chainByID     map[int64]store.Chain
	bindingsBySub map[int64][]store.SubscriptionChain
	chainsByGroup map[int64][]int64
	deviceCounts  map[int64]int
}

func (s *Server) loadSubscriptionHydrationMaps(ctx context.Context, subs []store.Subscription) (subscriptionHydrationMaps, error) {
	chains, err := s.store.ListChains(ctx)
	if err != nil {
		return subscriptionHydrationMaps{}, err
	}
	var allBindings []store.SubscriptionChain
	if len(subs) == 1 {
		allBindings, err = s.store.ListSubscriptionChains(ctx, subs[0].ID)
	} else {
		allBindings, err = s.store.ListAllSubscriptionChains(ctx)
	}
	if err != nil {
		return subscriptionHydrationMaps{}, err
	}
	groupLinks, err := s.store.ListAllAccessGroupChains(ctx)
	if err != nil {
		return subscriptionHydrationMaps{}, err
	}
	subIDs := make([]int64, len(subs))
	for i := range subs {
		subIDs[i] = subs[i].ID
	}
	deviceCounts, err := s.store.CountSubscriptionDevicesBySubIDs(ctx, subIDs)
	if err != nil {
		return subscriptionHydrationMaps{}, err
	}
	maps := subscriptionHydrationMaps{
		chainByID:     make(map[int64]store.Chain, len(chains)),
		bindingsBySub: make(map[int64][]store.SubscriptionChain),
		chainsByGroup: make(map[int64][]int64),
		deviceCounts:  deviceCounts,
	}
	for _, c := range chains {
		maps.chainByID[c.ID] = c
	}
	for _, b := range allBindings {
		maps.bindingsBySub[b.SubscriptionID] = append(maps.bindingsBySub[b.SubscriptionID], b)
	}
	for _, l := range groupLinks {
		maps.chainsByGroup[l.GroupID] = append(maps.chainsByGroup[l.GroupID], l.ChainID)
	}
	return maps, nil
}

func (s *Server) hydrateSubscriptionDTOs(ctx context.Context, subs []store.Subscription) ([]SubscriptionDTO, error) {
	items := make([]SubscriptionDTO, 0, len(subs))
	if len(subs) == 0 {
		return items, nil
	}
	maps, err := s.loadSubscriptionHydrationMaps(ctx, subs)
	if err != nil {
		return nil, err
	}
	onlineByEmail := s.snapshotObservedOnlineIPs()

	for _, subRec := range subs {
		dto := subscriptionToDTO(subRec, s.subPreviewer)
		dto.DeviceCount = maps.deviceCounts[subRec.ID]
		if len(onlineByEmail) > 0 && isEffectiveActiveSubscription(&subRec) {
			if ips := observedIPStrings(onlineByEmail[subRec.XrayEmail]); len(ips) > 0 {
				dto.ConnectedIP = ips[0]
				dto.OnlineIPs = ips
			}
		}
		effSet := make(map[int64]struct{})
		for _, b := range maps.bindingsBySub[subRec.ID] {
			c := maps.chainByID[b.ChainID]
			dto.ChainIDs = append(dto.ChainIDs, b.ChainID)
			effSet[b.ChainID] = struct{}{}
			dto.Chains = append(dto.Chains, SubscriptionChainDTO{
				ChainID:    b.ChainID,
				ChainName:  c.Name,
				ChainLabel: c.Label,
				ClientUUID: b.ClientUUID,
			})
		}
		if subRec.AccessGroupID != nil {
			for _, cid := range maps.chainsByGroup[*subRec.AccessGroupID] {
				effSet[cid] = struct{}{}
			}
		}
		dto.EffectiveChainIDs = make([]int64, 0, len(effSet))
		for cid := range effSet {
			dto.EffectiveChainIDs = append(dto.EffectiveChainIDs, cid)
		}
		slices.Sort(dto.EffectiveChainIDs)
		items = append(items, dto)
	}
	return items, nil
}
