package domain

import "time"

type OutboxStatus string

const (
	OutboxStatusPending OutboxStatus = "pending"
	OutboxStatusSent    OutboxStatus = "sent"
	OutboxStatusFailed  OutboxStatus = "failed"
)

type OutboxEvent struct {
	ID          string
	Topic       string
	Key         string
	EventType   string
	Payload     []byte
	Headers     map[string]string
	Status      OutboxStatus
	Attempts    int
	LastError   *string
	NextRetryAt time.Time
	CreatedAt   time.Time
	SentAt      *time.Time
}
