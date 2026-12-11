package types

import (
	"encoding/json"

	"google.golang.org/genproto/googleapis/type/money"
)

type Money struct {
	units        int64
	nanos        int32
	currencyCode string
}

func NewMoney(units int64, nanos int32, currencyCode string) Money {
	return Money{
		units:        units,
		nanos:        nanos,
		currencyCode: currencyCode,
	}
}

func (m *Money) Units() int64         { return m.units }
func (m *Money) Nanos() int32         { return m.nanos }
func (m *Money) CurrencyCode() string { return m.currencyCode }

func (m *Money) ToProto() *money.Money {
	return &money.Money{
		Units:        m.units,
		Nanos:        m.nanos,
		CurrencyCode: m.currencyCode,
	}
}

func MoneyFromProto(p *money.Money) Money {
	if p == nil {
		return Money{}
	}
	return Money{
		units:        p.Units,
		nanos:        p.Nanos,
		currencyCode: p.CurrencyCode,
	}
}

func (m *Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Units        int64  `json:"units"`
		Nanos        int32  `json:"nanos"`
		CurrencyCode string `json:"currency_code"`
	}{m.units, m.nanos, m.currencyCode})
}

func (m *Money) UnmarshalJSON(data []byte) error {
	var v struct {
		Units        int64  `json:"units"`
		Nanos        int32  `json:"nanos"`
		CurrencyCode string `json:"currency_code"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	m.units, m.nanos, m.currencyCode = v.Units, v.Nanos, v.CurrencyCode
	return nil
}
