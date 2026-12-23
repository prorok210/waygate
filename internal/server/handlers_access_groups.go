package server

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server/gen"
	"github.com/prorok210/waygate/internal/store"
)

func accessGroupToDTO(g store.AccessGroup) gen.AccessGroupDTO {
	chainIDs := g.ChainIDs
	if chainIDs == nil {
		chainIDs = []int64{}
	}
	return gen.AccessGroupDTO{
		Id:                       g.ID,
		Name:                     g.Name,
		Description:              g.Description,
		DefaultTrafficLimitBytes: g.DefaultTrafficLimitBytes,
		DefaultResetStrategy:     gen.TrafficResetStrategy(g.DefaultResetStrategy),
		ChainIds:                 chainIDs,
		SubscriptionCount:        g.SubscriptionCount,
		CreatedAt:                g.CreatedAt,
		UpdatedAt:                g.UpdatedAt,
	}
}

func (s *Server) accessGroupList(ctx context.Context) (gen.ListAccessGroupsResponseObject, error) {
	items, err := s.store.ListAccessGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]gen.AccessGroupDTO, 0, len(items))
	for _, g := range items {
		out = append(out, accessGroupToDTO(g))
	}
	return gen.ListAccessGroups200JSONResponse{Items: out}, nil
}

func (s *Server) accessGroupGet(ctx context.Context, id int64) (gen.GetAccessGroupResponseObject, error) {
	if id <= 0 {
		return gen.GetAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr("invalid access group id")}, nil
	}
	g, err := s.store.GetAccessGroupByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.GetAccessGroup404JSONResponse{NotFoundJSONResponse: notFoundErr("access group not found")}, nil
		}
		return gen.GetAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to load access group")}, nil
	}
	return gen.GetAccessGroup200JSONResponse(accessGroupToDTO(*g)), nil
}

func (s *Server) accessGroupCreate(ctx context.Context, ac *auth.AuthContext, body *gen.CreateAccessGroupRequest) (gen.CreateAccessGroupResponseObject, error) {
	if body == nil {
		return gen.CreateAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr("request body is required")}, nil
	}
	g, err := s.buildAccessGroupFromCreate(ctx, body)
	if err != nil {
		return gen.CreateAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr(err.Error())}, nil
	}
	if err := s.store.CreateAccessGroup(ctx, g); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return gen.CreateAccessGroup409JSONResponse{ConflictJSONResponse: conflictErr("access group name already exists")}, nil
		}
		if errors.Is(err, store.ErrInvalidInput) {
			return gen.CreateAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr("invalid access group input")}, nil
		}
		return gen.CreateAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to create access group")}, nil
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "access_group.create", "access_group", strconv.FormatInt(g.ID, 10), map[string]any{
		"name":      g.Name,
		"chain_ids": g.ChainIDs,
	})
	return gen.CreateAccessGroup201JSONResponse(accessGroupToDTO(*g)), nil
}

func (s *Server) buildAccessGroupFromCreate(ctx context.Context, body *gen.CreateAccessGroupRequest) (*store.AccessGroup, error) {
	name, err := validateSafeName(body.Name, 64, "name")
	if err != nil {
		return nil, err
	}
	var desc string
	if body.Description != nil {
		desc, err = validateOptionalText(*body.Description, 512, "description")
		if err != nil {
			return nil, err
		}
	}
	var limitBytes int64
	if body.DefaultTrafficLimitBytes != nil {
		if *body.DefaultTrafficLimitBytes < 0 {
			return nil, errors.New("default_traffic_limit_bytes must be >= 0")
		}
		limitBytes = *body.DefaultTrafficLimitBytes
	}
	strategy := "none"
	if body.DefaultResetStrategy != nil && strings.TrimSpace(string(*body.DefaultResetStrategy)) != "" {
		strategy = strings.TrimSpace(string(*body.DefaultResetStrategy))
		if !isValidTrafficResetStrategy(strategy) {
			return nil, errors.New("invalid default_reset_strategy")
		}
	}
	var chainIDs []int64
	if body.ChainIds != nil {
		chainIDs, _, err = s.validateExplicitChainIDs(ctx, *body.ChainIds)
		if err != nil {
			return nil, err
		}
	}
	return &store.AccessGroup{
		Name:                     name,
		Description:              desc,
		DefaultTrafficLimitBytes: limitBytes,
		DefaultResetStrategy:     strategy,
		ChainIDs:                 chainIDs,
	}, nil
}

func (s *Server) accessGroupUpdate(ctx context.Context, ac *auth.AuthContext, id int64, body *gen.PatchAccessGroupRequest) (gen.UpdateAccessGroupResponseObject, error) {
	if id <= 0 || body == nil {
		return gen.UpdateAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr("invalid access group update request")}, nil
	}
	g, err := s.store.GetAccessGroupByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.UpdateAccessGroup404JSONResponse{NotFoundJSONResponse: notFoundErr("access group not found")}, nil
		}
		return gen.UpdateAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to load access group")}, nil
	}
	if err := s.applyAccessGroupPatch(ctx, g, body); err != nil {
		return gen.UpdateAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr(err.Error())}, nil
	}
	if err := s.store.UpdateAccessGroup(ctx, g); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return gen.UpdateAccessGroup409JSONResponse{ConflictJSONResponse: conflictErr("access group name already exists")}, nil
		}
		if errors.Is(err, store.ErrNotFound) {
			return gen.UpdateAccessGroup404JSONResponse{NotFoundJSONResponse: notFoundErr("access group not found")}, nil
		}
		return gen.UpdateAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to update access group")}, nil
	}
	if tokens, tokErr := s.store.ListSubscriptionTokensByAccessGroupID(ctx, g.ID); tokErr == nil {
		for _, tok := range tokens {
			s.invalidateMirrorTokenCache(tok)
		}
	} else {
		s.effectiveLogger().WarnContext(ctx, "failed to list access group member tokens for mirror cache invalidation", "group_id", g.ID, "error", tokErr)
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "access_group.update", "access_group", strconv.FormatInt(g.ID, 10), map[string]any{
		"name":      g.Name,
		"chain_ids": g.ChainIDs,
	})
	return gen.UpdateAccessGroup200JSONResponse(accessGroupToDTO(*g)), nil
}

func (s *Server) applyAccessGroupPatch(ctx context.Context, g *store.AccessGroup, body *gen.PatchAccessGroupRequest) error {
	if body.Name != nil {
		name, err := validateSafeName(*body.Name, 64, "name")
		if err != nil {
			return err
		}
		g.Name = name
	}
	if body.Description != nil {
		desc, err := validateOptionalText(*body.Description, 512, "description")
		if err != nil {
			return err
		}
		g.Description = desc
	}
	if body.DefaultTrafficLimitBytes != nil {
		if *body.DefaultTrafficLimitBytes < 0 {
			return errors.New("default_traffic_limit_bytes must be >= 0")
		}
		g.DefaultTrafficLimitBytes = *body.DefaultTrafficLimitBytes
	}
	if body.DefaultResetStrategy != nil {
		strategy := strings.TrimSpace(string(*body.DefaultResetStrategy))
		if !isValidTrafficResetStrategy(strategy) {
			return errors.New("invalid default_reset_strategy")
		}
		g.DefaultResetStrategy = strategy
	}
	if body.ChainIds != nil {
		ids, _, err := s.validateExplicitChainIDs(ctx, *body.ChainIds)
		if err != nil {
			return err
		}
		g.ChainIDs = ids
	}
	return nil
}

func (s *Server) accessGroupDelete(ctx context.Context, ac *auth.AuthContext, id int64) (gen.DeleteAccessGroupResponseObject, error) {
	if id <= 0 {
		return gen.DeleteAccessGroup400JSONResponse{BadRequestJSONResponse: badReqErr("invalid access group id")}, nil
	}
	existing, err := s.store.GetAccessGroupByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return gen.DeleteAccessGroup404JSONResponse{NotFoundJSONResponse: notFoundErr("access group not found")}, nil
		}
		return gen.DeleteAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to load access group")}, nil
	}
	if existing.SubscriptionCount > 0 {
		return gen.DeleteAccessGroup409JSONResponse{ConflictJSONResponse: conflictErr("access group is still assigned to subscriptions")}, nil
	}
	if err := s.store.DeleteAccessGroup(ctx, id); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return gen.DeleteAccessGroup409JSONResponse{ConflictJSONResponse: conflictErr("access group is still assigned to subscriptions")}, nil
		}
		if errors.Is(err, store.ErrNotFound) {
			return gen.DeleteAccessGroup404JSONResponse{NotFoundJSONResponse: notFoundErr("access group not found")}, nil
		}
		return gen.DeleteAccessGroup500JSONResponse{InternalErrorJSONResponse: internalErr("failed to delete access group")}, nil
	}
	s.publishClusterPendingUpdated()
	_ = s.auth.Audit().Record(ctx, ac.Admin.Username, "access_group.delete", "access_group", strconv.FormatInt(id, 10), map[string]any{
		"name": existing.Name,
	})
	return gen.DeleteAccessGroup200JSONResponse{Ok: true}, nil
}

func (s *Server) validateSubscriptionAccessGroupID(ctx context.Context, groupID *int64) (*store.AccessGroup, error) {
	if groupID == nil {
		return nil, nil
	}
	if *groupID <= 0 {
		return nil, errors.New("access_group_id must be a positive integer")
	}
	ag, err := s.store.GetAccessGroupByID(ctx, *groupID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("access group not found")
		}
		return nil, err
	}
	return ag, nil
}

func badReqErr(msg string) gen.BadRequestJSONResponse {
	return gen.BadRequestJSONResponse(gen.ErrorEnvelope{Code: "bad_request", Error: msg})
}

func notFoundErr(msg string) gen.NotFoundJSONResponse {
	return gen.NotFoundJSONResponse(gen.ErrorEnvelope{Code: "not_found", Error: msg})
}

func conflictErr(msg string) gen.ConflictJSONResponse {
	return gen.ConflictJSONResponse(gen.ErrorEnvelope{Code: "conflict", Error: msg})
}

func forbiddenErr(code, msg string) gen.ForbiddenJSONResponse {
	return gen.ForbiddenJSONResponse(gen.ErrorEnvelope{Code: code, Error: msg})
}

func internalErr(msg string) gen.InternalErrorJSONResponse {
	return gen.InternalErrorJSONResponse(gen.ErrorEnvelope{Code: "internal_error", Error: msg})
}
