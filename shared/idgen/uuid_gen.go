package idgen

import "github.com/google/uuid"

type UUIDGen struct{}

func (UUIDGen) New() (string, error) {
	id, err := uuid.NewV7()
	return id.String(), err
} //TODO: перейти на uuidv7

func NewUUIDGen() UUIDGen {
	return UUIDGen{}
}
