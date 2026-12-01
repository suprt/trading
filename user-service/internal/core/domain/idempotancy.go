package domain

import "time"

type IdempotencyRecord struct {
	UserID          string
	RequestHash     string
	AccessToken     string
	RefreshToken    string
	AccessExpiresAt time.Time
}
