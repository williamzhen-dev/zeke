package auth

import "uuid"

// Artist is an artist's account.
type Artist struct {
	ID    uuid.UUID
	Name  string
	Email string
}
