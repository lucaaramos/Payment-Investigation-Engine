package money

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrInvalidAmount   = errors.New("invalid amount format")
	ErrInvalidCurrency = errors.New("invalid currency")
	ErrNegativeAmount  = errors.New("amount cannot be negative")
)

type Money int64

func ParseMoney(s string, currency Currency) (Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ErrInvalidAmount
	}

	negative := false
	if s[0] == '-' {
		negative = true
		s = s[1:]
	}

	parts := strings.Split(s, ".")
	var major, minor string
	if len(parts) == 1 {
		major = parts[0]
		minor = "00"
	} else if len(parts) == 2 {
		major = parts[0]
		minor = parts[1]
		if len(minor) > 2 {
			return 0, ErrInvalidAmount
		}
		for len(minor) < 2 {
			minor += "0"
		}
	} else {
		return 0, ErrInvalidAmount
	}

	majorInt, err := strconv.ParseInt(major, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	minorInt, err := strconv.ParseInt(minor, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}

	total := majorInt*100 + minorInt
	if negative {
		total = -total
	}
	if total < 0 {
		return 0, ErrNegativeAmount
	}

	return Money(total), nil
}

func (m Money) MajorUnits() string {
	if m < 0 {
		return "-" + (-m).MajorUnits()
	}
	major := m / 100
	minor := m % 100
	return fmt.Sprintf("%d.%02d", major, minor)
}

func (m Money) String() string { return m.MajorUnits() }

func (m Money) Int64() int64 { return int64(m) }

func (m Money) Add(other Money) Money   { return m + other }
func (m Money) Sub(other Money) Money   { return m - other }
func (m Money) Mul(factor int64) Money  { return m * Money(factor) }
func (m Money) Div(divisor int64) Money { return m / Money(divisor) }

func (m Money) Cmp(other Money) int {
	switch {
	case m < other:
		return -1
	case m > other:
		return 1
	default:
		return 0
	}
}

func (m Money) IsZero() bool     { return m == 0 }
func (m Money) IsPositive() bool { return m > 0 }
func (m Money) IsNegative() bool { return m < 0 }

func (m Money) Value() (driver.Value, error) { return int64(m), nil }
func (m *Money) Scan(value interface{}) error {
	switch v := value.(type) {
	case int64:
		*m = Money(v)
		return nil
	case int:
		*m = Money(v)
		return nil
	default:
		return errors.New("cannot scan into Money")
	}
}

type Currency string

const (
	CurrencyARS Currency = "ARS"
	CurrencyUSD Currency = "USD"
	CurrencyEUR Currency = "EUR"
	CurrencyBRL Currency = "BRL"
	CurrencyCLP Currency = "CLP"
	CurrencyCOP Currency = "COP"
	CurrencyMXN Currency = "MXN"
	CurrencyPEN Currency = "PEN"
	CurrencyUYU Currency = "UYU"
)

var validCurrencies = map[Currency]struct{}{
	CurrencyARS: {}, CurrencyUSD: {}, CurrencyEUR: {}, CurrencyBRL: {},
	CurrencyCLP: {}, CurrencyCOP: {}, CurrencyMXN: {}, CurrencyPEN: {},
	CurrencyUYU: {},
}

func ParseCurrency(s string) (Currency, error) {
	c := Currency(strings.ToUpper(strings.TrimSpace(s)))
	if _, ok := validCurrencies[c]; !ok {
		return "", ErrInvalidCurrency
	}
	return c, nil
}

func (c Currency) String() string { return string(c) }
func (c Currency) IsValid() bool  { _, ok := validCurrencies[c]; return ok }

func (c Currency) Value() (driver.Value, error) { return string(c), nil }
func (c *Currency) Scan(value interface{}) error {
	switch v := value.(type) {
	case string:
		parsed, err := ParseCurrency(v)
		if err != nil {
			return err
		}
		*c = parsed
		return nil
	default:
		return errors.New("cannot scan into Currency")
	}
}
