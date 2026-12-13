package types

import (
	"encoding/json"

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

func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.value)
}

func (d *Decimal) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &d.value)
}
