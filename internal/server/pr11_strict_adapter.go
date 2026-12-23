package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/server/gen"
	"github.com/prorok210/waygate/internal/server/gen/oapirt"
)

type pr11StrictAdapter struct {
	s *Server
}

var _ gen.StrictServerInterface = (*pr11StrictAdapter)(nil)

func (a *pr11StrictAdapter) ListAccessGroups(ctx context.Context, _ gen.ListAccessGroupsRequestObject) (gen.ListAccessGroupsResponseObject, error) {
	return a.s.accessGroupList(ctx)
}

func (a *pr11StrictAdapter) CreateAccessGroup(ctx context.Context, req gen.CreateAccessGroupRequestObject) (gen.CreateAccessGroupResponseObject, error) {
	return a.s.accessGroupCreate(ctx, authFromContext(ctx), req.Body)
}

func (a *pr11StrictAdapter) GetAccessGroup(ctx context.Context, req gen.GetAccessGroupRequestObject) (gen.GetAccessGroupResponseObject, error) {
	return a.s.accessGroupGet(ctx, req.Id)
}

func (a *pr11StrictAdapter) UpdateAccessGroup(ctx context.Context, req gen.UpdateAccessGroupRequestObject) (gen.UpdateAccessGroupResponseObject, error) {
	return a.s.accessGroupUpdate(ctx, authFromContext(ctx), req.Id, req.Body)
}

func (a *pr11StrictAdapter) DeleteAccessGroup(ctx context.Context, req gen.DeleteAccessGroupRequestObject) (gen.DeleteAccessGroupResponseObject, error) {
	return a.s.accessGroupDelete(ctx, authFromContext(ctx), req.Id)
}

func (a *pr11StrictAdapter) BulkUpdateSubscriptions(ctx context.Context, req gen.BulkUpdateSubscriptionsRequestObject) (gen.BulkUpdateSubscriptionsResponseObject, error) {
	return a.s.subscriptionsBulkUpdate(ctx, authFromContext(ctx), req.Body)
}

func (a *pr11StrictAdapter) ListSubscriptionDevices(ctx context.Context, req gen.ListSubscriptionDevicesRequestObject) (gen.ListSubscriptionDevicesResponseObject, error) {
	return a.s.listSubscriptionDevicesStrict(ctx, req.Id)
}

func (a *pr11StrictAdapter) DeleteSubscriptionDevice(ctx context.Context, req gen.DeleteSubscriptionDeviceRequestObject) (gen.DeleteSubscriptionDeviceResponseObject, error) {
	return a.s.deleteSubscriptionDeviceStrict(ctx, authFromContext(ctx), req.Id, req.DeviceId)
}

func (a *pr11StrictAdapter) SearchEntities(ctx context.Context, req gen.SearchEntitiesRequestObject) (gen.SearchEntitiesResponseObject, error) {
	return a.s.searchEntitiesStrict(ctx, authFromContext(ctx), req.Params)
}

func (a *pr11StrictAdapter) ValidateChainTopology(ctx context.Context, req gen.ValidateChainTopologyRequestObject) (gen.ValidateChainTopologyResponseObject, error) {
	return a.s.validateChainTopologyStrict(ctx, req.Body)
}

func authFromContext(ctx context.Context) *auth.AuthContext {
	ac, _ := ctx.Value(authContextKey{}).(*auth.AuthContext)
	return ac
}

func (s *Server) writePR11RequestError(w http.ResponseWriter, _ *http.Request, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.Is(err, oapirt.ErrBodyTooLarge) || errors.As(err, &maxBytesErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds maximum allowed size")
		return
	}
	writeError(w, http.StatusBadRequest, "bad_request", "invalid request payload or parameters")
}

func (s *Server) newPR11Wrapper() gen.ServerInterfaceWrapper {
	strictOpts := gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: s.writePR11RequestError,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			s.effectiveLogger().ErrorContext(r.Context(), "strict API handler failed",
				"method", r.Method,
				"path", r.URL.Path,
				"error", err,
			)
			writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		},
	}
	return gen.ServerInterfaceWrapper{
		Handler:          gen.NewStrictHandlerWithOptions(&pr11StrictAdapter{s: s}, nil, strictOpts),
		ErrorHandlerFunc: s.writePR11RequestError,
	}
}
