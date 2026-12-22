package dto

// CreateWebhookRequest is the POST /webhooks body (Slice 10.2).
type CreateWebhookRequest struct {
	Name string `json:"name" validate:"required,max=100"`
	URL  string `json:"url" validate:"required,max=2048"`
	// Format is json (the default), slack, discord or teams.
	Format string   `json:"format" validate:"omitempty,max=20"`
	Events []string `json:"events" validate:"required,min=1,max=200"`
}

// UpdateWebhookRequest is the PATCH /webhooks/{id} body; what's left out
// stays.
type UpdateWebhookRequest struct {
	Name    *string  `json:"name" validate:"omitempty,max=100"`
	URL     *string  `json:"url" validate:"omitempty,max=2048"`
	Events  []string `json:"events" validate:"omitempty,min=1,max=200"`
	Enabled *bool    `json:"enabled"`
}

// WebhookResponse is a webhook on the wire. Its URL is shown as its host:
// the rest may be a credential.
type WebhookResponse struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Format  string   `json:"format"`
	Host    string   `json:"host"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
	// DisabledReason is "failing" or "gone" when Vaultly turned it off.
	DisabledReason *string `json:"disabledReason"`
	FailingSince   *string `json:"failingSince"`
	// LastStatus and LastDeliveryAt are the newest delivery's; null without one.
	LastStatus     *string `json:"lastStatus"`
	LastDeliveryAt *string `json:"lastDeliveryAt"`
	CreatedByName  string  `json:"createdByName"`
	CreatedAt      string  `json:"createdAt"`
}

// CreatedWebhookResponse adds the signing secret, shown this once; null for
// a chat webhook, which isn't signed.
type CreatedWebhookResponse struct {
	WebhookResponse
	Secret *string `json:"secret"`
}

// WebhookSecretResponse is a rotated signing secret, shown this once.
type WebhookSecretResponse struct {
	Secret string `json:"secret"`
}

// WebhookDetailResponse is a webhook with its latest deliveries.
type WebhookDetailResponse struct {
	WebhookResponse
	Deliveries []WebhookDeliveryResponse `json:"deliveries"`
}

// WebhookDeliveryResponse is one event's delivery to a webhook.
type WebhookDeliveryResponse struct {
	ID       string `json:"id"`
	Event    string `json:"event"`
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	// NextAttemptAt is set while it's pending.
	NextAttemptAt  *string `json:"nextAttemptAt"`
	LastAttemptAt  *string `json:"lastAttemptAt"`
	ResponseStatus *int    `json:"responseStatus"`
	ResponseBody   string  `json:"responseBody"`
	Error          string  `json:"error"`
	DurationMS     *int    `json:"durationMs"`
	CreatedAt      string  `json:"createdAt"`
}
