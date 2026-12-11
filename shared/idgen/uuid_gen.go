package idgen

import "github.com/google/uuid"

type UUIDGen struct{}

func (UUIDGen) New() (string, error) {
	id, err := uuid.NewV7()
	return id.String(), err
}

func NewUUIDGen() UUIDGen {
	return UUIDGen{}
}
