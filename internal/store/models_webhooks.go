package store

import "time"

// Outbound event webhook delivery lifecycle statuses.
const (
	WebhookDeliveryPending   = "pending"
	WebhookDeliveryDelivered = "delivered"
	WebhookDeliveryFailed    = "failed"
	WebhookDeliveryDead      = "dead"
)

// EventWebhook represents a configured outbound HMAC-SHA256 signed event webhook endpoint.
type EventWebhook struct {
	ID             int64
	Name           string
	URL            string
	SecretEnc      string
	Events         []string
	Enabled        bool
	TimeoutSeconds int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	LastDeliveryAt *time.Time
	LastStatusCode *int
	LastError      string
}

// EventWebhookDelivery represents a single queued or completed delivery attempt record.
type EventWebhookDelivery struct {
	ID            int64
	WebhookID     int64
	EventID       string
	EventType     string
	PayloadJSON   string
	Status        string
	Attempts      int
	NextAttemptAt time.Time
	HTTPStatus    *int
	ErrorMessage  string
	DeliveredAt   *time.Time
	CreatedAt     time.Time
}

// ClaimedEventWebhookDelivery pairs a locked delivery row with its parent webhook target details.
type ClaimedEventWebhookDelivery struct {
	Delivery EventWebhookDelivery
	Webhook  EventWebhook
}

// EventWebhookDeliveryFilter specifies pagination and optional status filtering for delivery history.
type EventWebhookDeliveryFilter struct {
	WebhookID int64
	Status    string
	Limit     int
	Offset    int
}
