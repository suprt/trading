package types

import (
	"google.golang.org/genproto/googleapis/type/decimal"
)

type Decimal struct {
	value string
}

func NewDecimal(value string) Decimal {
	return Decimal{value: value}
}

func (d Decimal) Value() string { return d.value }

func (d Decimal) ToProto() *decimal.Decimal {
	return &decimal.Decimal{Value: d.value}
}

func DecimalFromProto(p *decimal.Decimal) Decimal {
	if p == nil {
		return Decimal{}
	}
	return Decimal{value: p.Value}
}
