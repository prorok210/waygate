package server

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/webhooks"
)

const maxWebhookNameRunes = 100

type createEventWebhookRequest struct {
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	Enabled        *bool    `json:"enabled,omitempty"`
	TimeoutSeconds *int     `json:"timeout_seconds,omitempty"`
}

type patchEventWebhookRequest struct {
	Name           *string   `json:"name,omitempty"`
	URL            *string   `json:"url,omitempty"`
	Events         *[]string `json:"events,omitempty"`
	Enabled        *bool     `json:"enabled,omitempty"`
	TimeoutSeconds *int      `json:"timeout_seconds,omitempty"`
}

func (s *Server) routeWebhooks(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListEventWebhooks(r.Context())
		if err != nil {
			writeStoreError(w, err, "", "")
			return
		}
		dtos := make([]EventWebhookDTO, 0, len(items))
		for _, item := range items {
			dtos = append(dtos, eventWebhookToDTO(item))
		}
		writeList(w, dtos)
	case http.MethodPost:
		s.handleCreateWebhook(w, r, ac)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func validateWebhookName(raw string) (string, string) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", "name is required"
	}
	if utf8.RuneCountInString(name) > maxWebhookNameRunes {
		return "", "name must be at most 100 characters"
	}
	return name, ""
}

func validateWebhookTimeoutSeconds(raw *int, defaultVal int) (int, string) {
	if raw == nil {
		return defaultVal, ""
	}
	if *raw < 1 || *raw > webhooks.MaxTimeoutSeconds {
		return 0, "timeout_seconds must be between 1 and 30"
	}
	return *raw, ""
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext) {
	if requireJSONContentType(w, r) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption cipher is not configured")
		return
	}
	var req createEventWebhookRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	name, errMsg := validateWebhookName(req.Name)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", errMsg)
		return
	}
	targetURL, err := webhooks.ValidateTargetURL(strings.TrimSpace(req.URL))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	events, err := webhooks.ValidateEvents(req.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	timeoutSec, errMsg := validateWebhookTimeoutSeconds(req.TimeoutSeconds, webhooks.DefaultTimeoutSeconds)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", errMsg)
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	rawSecret, err := webhooks.GenerateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate webhook signing secret")
		return
	}

	now := s.now().UTC()
	rec := &store.EventWebhook{
		Name:           name,
		URL:            targetURL,
		Events:         events,
		Enabled:        enabled,
		TimeoutSeconds: timeoutSec,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.CreateEventWebhookWithSeal(r.Context(), rec, func(webhookID int64) (string, error) {
		return crypto.EncryptField(s.cipher, rawSecret, store.AADEventWebhookSecret(webhookID))
	}); err != nil {
		writeStoreError(w, err, "", "webhook with this name already exists")
		return
	}

	s.recordWebhookAudit(r, ac, "webhook.create", rec.ID, map[string]any{
		"name":            rec.Name,
		"url":             rec.URL,
		"events":          rec.Events,
		"enabled":         rec.Enabled,
		"timeout_seconds": rec.TimeoutSeconds,
	})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, CreateEventWebhookResponse{
		Webhook: eventWebhookToDTO(*rec),
		Secret:  rawSecret,
	})
}

func (s *Server) routeWebhookByID(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid webhook id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		item, err := s.store.GetEventWebhookByID(r.Context(), id)
		if err != nil {
			writeStoreError(w, err, "webhook not found", "")
			return
		}
		writeJSON(w, http.StatusOK, eventWebhookToDTO(*item))
	case http.MethodPatch:
		s.handlePatchWebhook(w, r, ac, id)
	case http.MethodDelete:
		s.handleDeleteWebhook(w, r, ac, id)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

func (s *Server) handlePatchWebhook(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if requireJSONContentType(w, r) {
		return
	}
	if !s.requireStepUp(w, ac) {
		return
	}
	var req patchEventWebhookRequest
	if err := decodeStrictJSON(w, r, &req, false); err != nil {
		handleDecodeError(w, err)
		return
	}
	var patchErr string
	updated, err := s.store.PatchEventWebhook(r.Context(), id, func(existing *store.EventWebhook) error {
		if msg := applyWebhookPatchValues(existing, req); msg != "" {
			patchErr = msg
			return store.ErrInvalidInput
		}
		existing.UpdatedAt = s.now().UTC()
		return nil
	})
	if patchErr != "" {
		writeError(w, http.StatusBadRequest, "bad_request", patchErr)
		return
	}
	if err != nil {
		writeStoreError(w, err, "webhook not found", "webhook with this name already exists")
		return
	}
	s.recordWebhookAudit(r, ac, "webhook.update", updated.ID, map[string]any{
		"name":            updated.Name,
		"url":             updated.URL,
		"events":          updated.Events,
		"enabled":         updated.Enabled,
		"timeout_seconds": updated.TimeoutSeconds,
	})
	writeJSON(w, http.StatusOK, eventWebhookToDTO(*updated))
}

func applyWebhookPatchValues(target *store.EventWebhook, req patchEventWebhookRequest) string {
	if req.Name != nil {
		name, errMsg := validateWebhookName(*req.Name)
		if errMsg != "" {
			return errMsg
		}
		target.Name = name
	}
	if req.URL != nil {
		cleanURL, err := webhooks.ValidateTargetURL(strings.TrimSpace(*req.URL))
		if err != nil {
			return err.Error()
		}
		target.URL = cleanURL
	}
	if req.Events != nil {
		events, err := webhooks.ValidateEvents(*req.Events)
		if err != nil {
			return err.Error()
		}
		target.Events = events
	}
	if req.Enabled != nil {
		target.Enabled = *req.Enabled
	}
	if req.TimeoutSeconds != nil {
		timeoutSec, errMsg := validateWebhookTimeoutSeconds(req.TimeoutSeconds, target.TimeoutSeconds)
		if errMsg != "" {
			return errMsg
		}
		target.TimeoutSeconds = timeoutSec
	}
	return ""
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request, ac *auth.AuthContext, id int64) {
	if !s.requireStepUp(w, ac) {
		return
	}
	existing, err := s.store.GetEventWebhookByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	if err := s.store.DeleteEventWebhook(r.Context(), id); err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	s.recordWebhookAudit(r, ac, "webhook.delete", id, map[string]any{
		"name": existing.Name,
		"url":  existing.URL,
	})
	writeJSON(w, http.StatusOK, OKResponse{OK: true})
}

func (s *Server) routeWebhookRotateSecret(w http.ResponseWriter, r *http.Request) {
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
	if s.cipher == nil {
		writeServiceUnavailable(w, "encryption cipher is not configured")
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid webhook id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	existing, err := s.store.GetEventWebhookByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}

	rawSecret, err := webhooks.GenerateSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to generate webhook signing secret")
		return
	}

	secretEnc, err := crypto.EncryptField(s.cipher, rawSecret, store.AADEventWebhookSecret(existing.ID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to seal webhook signing secret")
		return
	}
	updatedAt := s.now().UTC()
	if err := s.store.RotateEventWebhookSecret(r.Context(), existing.ID, secretEnc, updatedAt); err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	existing.UpdatedAt = updatedAt
	s.recordWebhookAudit(r, ac, "webhook.rotate_secret", existing.ID, map[string]any{
		"name": existing.Name,
	})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, RotateEventWebhookSecretResponse{
		Webhook: eventWebhookToDTO(*existing),
		Secret:  rawSecret,
	})
}

func (s *Server) routeWebhookTest(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.webhookTestLimiter != nil {
		key := "admin:" + strconv.FormatInt(ac.Admin.ID, 10)
		if allowed, retryAfter := s.webhookTestLimiter.Allow(key); !allowed {
			writeRateLimitError(w, retryAfter, "too many webhook test requests")
			return
		}
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid webhook id")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	if s.webhookTester == nil {
		writeServiceUnavailable(w, "webhook dispatcher is not configured")
		return
	}
	dlv, err := s.webhookTester.DeliverTest(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	auditMeta := map[string]any{
		"delivery_id": dlv.ID,
		"event_id":    dlv.EventID,
		"status":      dlv.Status,
	}
	if dlv.HTTPStatus != nil {
		auditMeta["http_status"] = *dlv.HTTPStatus
	}
	s.recordWebhookAudit(r, ac, "webhook.test", id, auditMeta)
	writeJSON(w, http.StatusOK, eventWebhookDeliveryToDTO(*dlv))
}

func (s *Server) routeWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	id, err := parsePositiveID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid webhook id")
		return
	}
	if _, err := s.store.GetEventWebhookByID(r.Context(), id); err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	limit, offset, errMsg := parseWebhookDeliveryPagination(r)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", errMsg)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" {
		switch status {
		case store.WebhookDeliveryPending, store.WebhookDeliveryDelivered, store.WebhookDeliveryFailed, store.WebhookDeliveryDead:
		default:
			writeError(w, http.StatusBadRequest, "bad_request", "invalid status filter; must be pending, delivered, failed, or dead")
			return
		}
	}
	items, total, err := s.store.ListEventWebhookDeliveries(r.Context(), store.EventWebhookDeliveryFilter{
		WebhookID: id,
		Status:    status,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeStoreError(w, err, "webhook not found", "")
		return
	}
	dtos := make([]EventWebhookDeliveryDTO, 0, len(items))
	for _, item := range items {
		dtos = append(dtos, eventWebhookDeliveryToDTO(item))
	}
	writePagedList(w, dtos, total)
}

func (s *Server) recordWebhookAudit(r *http.Request, ac *auth.AuthContext, action string, webhookID int64, meta map[string]any) {
	auditCtx, cancel := detachedTimeoutContext(r.Context(), postCommitAuditTimeout)
	defer cancel()
	_ = s.auth.Audit().Record(auditCtx, ac.Admin.Username, action, "event_webhook", strconv.FormatInt(webhookID, 10), meta)
}

func parseWebhookDeliveryPagination(r *http.Request) (int, int, string) {
	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			return 0, 0, "limit must be an integer between 1 and 200"
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return 0, 0, "offset must be a non-negative integer"
		}
		offset = v
	}
	return limit, offset, ""
}
