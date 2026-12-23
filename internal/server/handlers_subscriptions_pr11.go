package server

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server/gen"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/topology"
)

const maxBulkSubscriptionIDs = 200

type bulkOpSpec struct {
	ids       []int64
	action    gen.BulkSubscriptionAction
	groupID   *int64
	chainIDs  []int64
	extendDay int
	status    string
}

func (s *Server) subscriptionsBulkUpdate(ctx context.Context, ac *auth.AuthContext, body *gen.BulkSubscriptionsRequest) (gen.BulkUpdateSubscriptionsResponseObject, error) {
	spec, err := s.parseAndValidateBulkRequest(ctx, body)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.BulkUpdateSubscriptions404JSONResponse{NotFoundJSONResponse: notFoundErr(err.Error())}, nil
		}
		return gen.BulkUpdateSubscriptions400JSONResponse{BadRequestJSONResponse: badReqErr(err.Error())}, nil
	}

	unlock := s.lockReconcile()
	defer unlock()

	_, chainUpdates, err := s.prepareBulkChainUpdates(ctx, spec)
	if err != nil {
		return bulkUpdateErrorResponse(err, "failed to prepare bulk update"), nil
	}

	now := s.now().UTC()
	mutateFn := buildBulkMutator(spec, now)
	updated, err := s.store.ApplySubscriptionsBulkUpdate(ctx, spec.ids, mutateFn, chainUpdates)
	if err != nil {
		return bulkUpdateErrorResponse(err, "failed to apply bulk update"), nil
	}

	for i := range updated {
		s.invalidateMirrorTokenCache(updated[i].SubToken)
	}
	s.publishClusterPendingUpdated()

	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.bulk", "subscription", string(spec.action), bulkSubscriptionAuditMeta(spec, len(updated)))
	return gen.BulkUpdateSubscriptions200JSONResponse{
		Action:          spec.action,
		UpdatedCount:    len(updated),
		SubscriptionIds: spec.ids,
	}, nil
}

func bulkUpdateErrorResponse(err error, fallback string) gen.BulkUpdateSubscriptionsResponseObject {
	if errors.Is(err, store.ErrNotFound) {
		return gen.BulkUpdateSubscriptions404JSONResponse{NotFoundJSONResponse: notFoundErr("one or more subscriptions or chains not found")}
	}
	if errors.Is(err, store.ErrInvalidInput) {
		return gen.BulkUpdateSubscriptions400JSONResponse{BadRequestJSONResponse: badReqErr("invalid bulk subscription update")}
	}
	if errors.Is(err, store.ErrConflict) {
		return gen.BulkUpdateSubscriptions409JSONResponse{ConflictJSONResponse: conflictErr("bulk subscription update conflicted")}
	}
	return gen.BulkUpdateSubscriptions500JSONResponse{InternalErrorJSONResponse: internalErr(fallback)}
}

func bulkSubscriptionAuditMeta(spec bulkOpSpec, updatedCount int) map[string]any {
	meta := map[string]any{
		"action":        string(spec.action),
		"updated_count": updatedCount,
		"ids":           spec.ids,
	}
	switch spec.action {
	case gen.AssignAccessGroup:
		if spec.groupID != nil {
			meta["access_group_id"] = *spec.groupID
		} else {
			meta["access_group_id"] = nil
		}
	case gen.SetChains:
		meta["chain_ids"] = spec.chainIDs
	case gen.ExtendExpiryDays:
		meta["extend_days"] = spec.extendDay
	case gen.SetStatus:
		meta["status"] = spec.status
	}
	return meta
}

func (s *Server) parseAndValidateBulkRequest(ctx context.Context, body *gen.BulkSubscriptionsRequest) (bulkOpSpec, error) {
	if body == nil {
		return bulkOpSpec{}, errors.New("request body is required")
	}
	ids, err := normalizeBulkSubscriptionIDs(body.SubscriptionIds)
	if err != nil {
		return bulkOpSpec{}, err
	}
	spec := bulkOpSpec{ids: ids, action: body.Action}
	if err := s.applyBulkActionParams(ctx, body, &spec); err != nil {
		return bulkOpSpec{}, err
	}
	return spec, nil
}

func (s *Server) applyBulkActionParams(ctx context.Context, body *gen.BulkSubscriptionsRequest, spec *bulkOpSpec) error {
	switch body.Action {
	case gen.AssignAccessGroup:
		if _, err := s.validateSubscriptionAccessGroupID(ctx, body.AccessGroupId); err != nil {
			return err
		}
		spec.groupID = body.AccessGroupId
	case gen.SetChains:
		if body.ChainIds == nil {
			return errors.New("chain_ids is required for set_chains")
		}
		cids, _, err := s.validateExplicitChainIDs(ctx, *body.ChainIds)
		if err != nil {
			return err
		}
		spec.chainIDs = cids
	case gen.ExtendExpiryDays:
		if body.ExtendDays == nil || *body.ExtendDays < 1 || *body.ExtendDays > 3650 {
			return errors.New("extend_days must be between 1 and 3650")
		}
		spec.extendDay = *body.ExtendDays
	case gen.ResetTraffic:
	case gen.SetStatus:
		return applyBulkStatusParam(body.Status, spec)
	default:
		return errors.New("unsupported bulk action")
	}
	return nil
}

func applyBulkStatusParam(raw *gen.BulkSubscriptionsRequestStatus, spec *bulkOpSpec) error {
	if raw == nil {
		return errors.New("status is required for set_status")
	}
	st := string(*raw)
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
	if spec.action != gen.SetChains {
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
	case gen.AssignAccessGroup:
		return func(sub *store.Subscription) {
			if spec.groupID == nil {
				sub.AccessGroupID = nil
				return
			}
			v := *spec.groupID
			sub.AccessGroupID = &v
		}
	case gen.ExtendExpiryDays:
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
	case gen.ResetTraffic:
		return func(sub *store.Subscription) {
			sub.TrafficUsedBytes = 0
			ts := now
			sub.LastResetAt = &ts
			if sub.Status != topology.UserStatusDisabled {
				sub.Status = reevaluateSubscriptionQuotaStatus(sub, now)
			}
		}
	case gen.SetStatus:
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

func (s *Server) listSubscriptionDevicesStrict(ctx context.Context, subID int64) (gen.ListSubscriptionDevicesResponseObject, error) {
	if subID <= 0 {
		return gen.ListSubscriptionDevices400JSONResponse{BadRequestJSONResponse: badReqErr("invalid subscription id")}, nil
	}
	subRec, err := s.store.GetSubscriptionByID(ctx, subID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.ListSubscriptionDevices404JSONResponse{NotFoundJSONResponse: notFoundErr("subscription not found")}, nil
		}
		return gen.ListSubscriptionDevices500JSONResponse{InternalErrorJSONResponse: internalErr("failed to load subscription")}, nil
	}
	devices, err := s.store.ListSubscriptionDevices(ctx, subID)
	if err != nil {
		return nil, err
	}
	items := make([]gen.SubscriptionDeviceDTO, 0, len(devices))
	for _, d := range devices {
		items = append(items, gen.SubscriptionDeviceDTO{
			Id:          d.ID,
			HwidPrefix:  d.HWIDPrefix,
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
	return gen.ListSubscriptionDevices200JSONResponse{
		Items:      items,
		MaxDevices: subRec.MaxDevices,
		HwidMode:   gen.HWIDMode(mode),
	}, nil
}

func (s *Server) deleteSubscriptionDeviceStrict(ctx context.Context, ac *auth.AuthContext, subID, deviceID int64) (gen.DeleteSubscriptionDeviceResponseObject, error) {
	if subID <= 0 || deviceID <= 0 {
		return gen.DeleteSubscriptionDevice400JSONResponse{BadRequestJSONResponse: badReqErr("invalid subscription or device id")}, nil
	}
	if err := s.store.DeleteSubscriptionDevice(ctx, subID, deviceID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.DeleteSubscriptionDevice404JSONResponse{NotFoundJSONResponse: notFoundErr("device binding not found")}, nil
		}
		return gen.DeleteSubscriptionDevice500JSONResponse{InternalErrorJSONResponse: internalErr("failed to delete device binding")}, nil
	}
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "subscription.device.delete", "subscription", strconv.FormatInt(subID, 10), map[string]any{
		"device_id": deviceID,
	})
	return gen.DeleteSubscriptionDevice200JSONResponse{Ok: true}, nil
}
