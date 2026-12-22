package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prorok210/waygate/internal/proto"
	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

const coreInstallProxyWriteDeadline = 6 * time.Minute

type nodeCoreInstallRequest struct {
	CoreType  string `json:"core_type"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Delivery  string `json:"delivery"`
	SourceURL string `json:"source_url"`
	Reinstall bool   `json:"reinstall"`
}

func (s *Server) routeNodeCoreInstall(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	var req nodeCoreInstallRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}

	validated, err := clustersync.ValidateCoreInstallRequest(clustersync.CoreInstallRequest{
		CoreType:  req.CoreType,
		Version:   req.Version,
		SHA256:    req.SHA256,
		Delivery:  req.Delivery,
		SourceURL: req.SourceURL,
		Reinstall: req.Reinstall,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	installCtx, cancelInstall := s.coreInstallContext(r.Context(), w, validated.Delivery)
	defer cancelInstall()

	res, err := s.nodes.InstallNodeCore(installCtx, id, validated)
	if err != nil {
		s.writeCoreInstallError(w, err)
		return
	}

	postCtx, cancelAudit := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancelAudit()
	auditAction := "node.core.install"
	if validated.Reinstall {
		auditAction = "node.core.reinstall"
	}
	_ = s.auth.Audit().Record(postCtx, ac.Admin.Username, auditAction, "node", strconv.FormatInt(id, 10), map[string]any{
		"core_type": res.CoreType,
		"version":   res.Version,
		"delivery":  res.Delivery,
		"reinstall": validated.Reinstall,
	})
	s.publishNodeActionStatusIfNeeded(postCtx, id, nil)

	writeJSON(w, http.StatusAccepted, InstallNodeCoreResponseDTO{
		JobID:    res.JobID,
		CoreType: res.CoreType,
		Version:  res.Version,
		State:    res.State,
		Delivery: res.Delivery,
	})
}

func (s *Server) routeNodeCoreInstallStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}
	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	st, err := s.nodes.GetNodeCoreInstallStatus(r.Context(), id)
	if err != nil {
		s.writeCoreInstallStatusError(w, err)
		return
	}
	if st == nil {
		st = &proto.InstallCoreStatusResponse{State: proto.CoreInstallStateIdle}
	}
	writeJSON(w, http.StatusOK, CoreInstallStatusDTO{
		JobID:           st.JobID,
		CoreType:        st.CoreType,
		State:           st.State,
		Version:         st.Version,
		PreviousVersion: st.PreviousVersion,
		Reinstall:       st.Reinstall,
		ProgressPct:     st.ProgressPct,
		Error:           st.Error,
		StartedAt:       st.StartedAt,
		FinishedAt:      st.FinishedAt,
	})
}

func (s *Server) routeNodeCoreReleases(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid node id")
		return
	}

	q := r.URL.Query()
	coreType := strings.ToLower(strings.TrimSpace(q.Get("core_type")))
	if coreType != proto.CoreTypeXray && coreType != proto.CoreTypeSingbox {
		writeError(w, http.StatusBadRequest, "bad_request", "core_type query parameter must be 'xray' or 'singbox'")
		return
	}
	includePrerelease, err := parseOptionalBoolQuery(q.Get("include_prerelease"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "include_prerelease must be a boolean")
		return
	}
	forceRefresh, err := parseOptionalBoolQuery(q.Get("refresh"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "refresh must be a boolean")
		return
	}

	if _, err := s.store.GetNodeByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "node not found", "")
		return
	}
	if s.nodes == nil {
		writeServiceUnavailable(w, "node controller is not configured")
		return
	}

	catalog, err := s.nodes.ListNodeCoreReleases(r.Context(), id, coreType, includePrerelease, forceRefresh)
	if err != nil {
		s.writeCoreReleasesError(w, id, coreType, err)
		return
	}
	items := make([]CoreReleaseItemDTO, 0, len(catalog.Items))
	for _, item := range catalog.Items {
		items = append(items, CoreReleaseItemDTO{
			Version:     item.Version,
			Tag:         item.Tag,
			PublishedAt: item.PublishedAt,
			Latest:      item.Latest,
			Prerelease:  item.Prerelease,
			AssetName:   item.AssetName,
			SHA256:      item.SHA256,
			DownloadURL: item.DownloadURL,
			SizeBytes:   item.SizeBytes,
		})
	}
	writeJSON(w, http.StatusOK, CoreReleaseCatalogDTO{
		CoreType:  catalog.CoreType,
		Arch:      catalog.Arch,
		Repo:      catalog.Repo,
		FetchedAt: catalog.FetchedAt,
		Items:     items,
	})
}

func (s *Server) coreInstallContext(reqCtx context.Context, w http.ResponseWriter, delivery string) (context.Context, context.CancelFunc) {
	if delivery == clustersync.CoreInstallDeliveryProxyViaCP {
		rc := http.NewResponseController(w)
		_ = rc.SetWriteDeadline(time.Now().Add(coreInstallProxyWriteDeadline))
		return context.WithTimeout(reqCtx, coreInstallProxyWriteDeadline)
	}
	return detachedTimeoutContext(reqCtx, postCommitSyncTimeout)
}

func (s *Server) writeCoreInstallError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node not found")
	case errors.Is(err, clustersync.ErrCoreInstallInProgress):
		writeError(w, http.StatusConflict, "install_in_progress", err.Error())
	case errors.Is(err, clustersync.ErrCoreVersionAlreadyInstalled):
		writeError(w, http.StatusConflict, "version_already_installed", err.Error())
	case errors.Is(err, clustersync.ErrCoreUnavailable):
		writeError(w, http.StatusConflict, "unsupported_operation", err.Error())
	case errors.Is(err, clustersync.ErrCoreInstallSHA256Mismatch):
		writeError(w, http.StatusBadRequest, "sha256_mismatch", err.Error())
	case errors.Is(err, clustersync.ErrCoreInstallUnsupported),
		errors.Is(err, clustersync.ErrCoreInstallInvalid),
		errors.Is(err, clustersync.ErrInvalidConfig),
		errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, clustersync.ErrCoreInstallArtifactTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "core artifact exceeds 64 MiB limit")
	case errors.Is(err, clustersync.ErrCoreReleasesUnavailable):
		writeError(w, http.StatusBadGateway, "core_releases_unavailable", "failed to resolve official release SHA-256 from GitHub")
	default:
		writeError(w, http.StatusBadGateway, "node_core_install_failed", "failed to start core binary installation")
	}
}

func (s *Server) writeCoreReleasesError(w http.ResponseWriter, nodeID int64, coreType string, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node not found")
	case errors.Is(err, clustersync.ErrCoreInstallUnsupported),
		errors.Is(err, clustersync.ErrCoreInstallInvalid),
		errors.Is(err, clustersync.ErrInvalidConfig),
		errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, clustersync.ErrCoreReleasesUnavailable):
		s.effectiveLogger().Warn("failed to load core releases from GitHub",
			"node_id", nodeID,
			"core_type", coreType,
			"error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes),
		)
		writeError(w, http.StatusBadGateway, "core_releases_unavailable", "failed to fetch official releases from GitHub")
	default:
		s.effectiveLogger().Warn("failed to load node core releases",
			"node_id", nodeID,
			"core_type", coreType,
			"error", sanitizeReconcileDiagnosticText(err.Error(), maxReconcileLogRunes),
		)
		writeError(w, http.StatusBadGateway, "node_core_releases_failed", "failed to load node core releases")
	}
}

func (s *Server) writeCoreInstallStatusError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "node not found")
	case errors.Is(err, clustersync.ErrCoreUnavailable):
		writeError(w, http.StatusConflict, "unsupported_operation", err.Error())
	case errors.Is(err, clustersync.ErrCoreInstallInvalid),
		errors.Is(err, clustersync.ErrInvalidConfig),
		errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		writeError(w, http.StatusBadGateway, "node_core_install_status_failed", "failed to fetch core installation status")
	}
}
