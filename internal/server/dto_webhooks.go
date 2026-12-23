package server

import (
	"time"

	"github.com/prorok210/waygate/internal/store"
)

// EventWebhookDTO exposes outbound event webhook metadata without signing secrets.
type EventWebhookDTO struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	URL            string     `json:"url"`
	Events         []string   `json:"events"`
	Enabled        bool       `json:"enabled"`
	TimeoutSeconds int        `json:"timeout_seconds"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	LastDeliveryAt *time.Time `json:"last_delivery_at,omitempty"`
	LastStatusCode *int       `json:"last_status_code,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
}

// CreateEventWebhookResponse returns the newly created webhook together with its one-time signing secret.
type CreateEventWebhookResponse struct {
	Webhook EventWebhookDTO `json:"webhook"`
	Secret  string          `json:"secret"`
}

// RotateEventWebhookSecretResponse returns the updated webhook metadata and the new one-time signing secret.
type RotateEventWebhookSecretResponse struct {
	Webhook EventWebhookDTO `json:"webhook"`
	Secret  string          `json:"secret"`
}

// EventWebhookDeliveryDTO exposes a single outbound webhook delivery record.
type EventWebhookDeliveryDTO struct {
	ID            int64      `json:"id"`
	WebhookID     int64      `json:"webhook_id"`
	EventID       string     `json:"event_id"`
	EventType     string     `json:"event_type"`
	PayloadJSON   string     `json:"payload_json"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	HTTPStatus    *int       `json:"http_status,omitempty"`
	ErrorMessage  string     `json:"error_message,omitempty"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

func eventWebhookToDTO(w store.EventWebhook) EventWebhookDTO {
	events := w.Events
	if events == nil {
		events = []string{}
	}
	return EventWebhookDTO{
		ID:             w.ID,
		Name:           w.Name,
		URL:            w.URL,
		Events:         events,
		Enabled:        w.Enabled,
		TimeoutSeconds: w.TimeoutSeconds,
		CreatedAt:      w.CreatedAt,
		UpdatedAt:      w.UpdatedAt,
		LastDeliveryAt: w.LastDeliveryAt,
		LastStatusCode: w.LastStatusCode,
		LastError:      w.LastError,
	}
}

func eventWebhookDeliveryToDTO(d store.EventWebhookDelivery) EventWebhookDeliveryDTO {
	return EventWebhookDeliveryDTO{
		ID:            d.ID,
		WebhookID:     d.WebhookID,
		EventID:       d.EventID,
		EventType:     d.EventType,
		PayloadJSON:   d.PayloadJSON,
		Status:        d.Status,
		Attempts:      d.Attempts,
		NextAttemptAt: d.NextAttemptAt,
		HTTPStatus:    d.HTTPStatus,
		ErrorMessage:  d.ErrorMessage,
		DeliveredAt:   d.DeliveredAt,
		CreatedAt:     d.CreatedAt,
	}
}
