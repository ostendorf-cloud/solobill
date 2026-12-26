// SPDX-License-Identifier: Elastic-2.0

package depreciation

import "fmt"

// The fields a validation can name.
const (
	FieldMethod       = "method"
	FieldAcquired     = "acquired_on"
	FieldLife         = "useful_life_months"
	FieldAmount       = "gross_cents"
	FieldOpeningYear  = "opening_year"
	FieldOpeningValue = "opening_value_cents"
)

// Error is a field of an asset that the law or the arithmetic refuses.
type Error struct{ Field, Reason string }

func (e *Error) Error() string { return e.Field + ": " + e.Reason }

// Input is an asset to check.
type Input struct {
	Asset
	// NetCents is the price without VAT, which the limits are compared with, also when the VAT is
	// not deductible and so part of the base.
	NetCents int64
	// Intangible says that the asset cannot be touched, such as software.
	Intangible bool
}

func refuse(field, format string, args ...any) error {
	return &Error{Field: field, Reason: fmt.Sprintf(format, args...)}
}

// Validate returns an *Error for the first wrong field. The limits and dates of a method are
// checked for a purchase. For an opening entry only the degressive window is checked: the method
// was chosen in an earlier year. A pool of
// a year without a row of the law has nothing left.
func Validate(in Input) error {
	switch in.Method {
	case Linear, Degressive, LowValue, Pool, OneYear:
	default:
		return refuse(FieldMethod, "not a method")
	}
	if in.Intangible && in.Method != Linear && in.Method != OneYear {
		return refuse(FieldMethod, "an intangible asset is linear or one year")
	}
	if in.CostCents <= 0 || in.NetCents <= 0 || in.NetCents > in.CostCents {
		return refuse(FieldAmount, "not a price")
	}
	if needsLife := in.Method == Linear || in.Method == Degressive; needsLife != (in.LifeMonths != 0) {
		if needsLife {
			return refuse(FieldLife, "required")
		}
		return refuse(FieldLife, "only for linear and degressive")
	}
	if in.LifeMonths < 0 || in.LifeMonths > MaxLifeMonths {
		return refuse(FieldLife, "1 to %d months", MaxLifeMonths)
	}
	if in.Method == Degressive {
		if _, ok := ruleOn(Degressive, in.Acquired); !ok {
			return refuse(FieldMethod, "the law has no degressive depreciation for this day of purchase")
		}
	}
	if in.Opening != nil {
		return validateOpening(in)
	}
	if in.Method == LowValue || in.Method == Pool || in.Method == OneYear {
		r, ok := ruleOn(in.Method, in.Acquired)
		if !ok {
			return refuse(FieldMethod, "not for this day of purchase")
		}
		if in.Method == LowValue && in.NetCents > r.maxNet {
			return refuse(FieldMethod, "a low-value asset costs at most %d EUR without VAT", r.maxNet/100)
		}
		if in.Method == Pool && (in.NetCents <= r.aboveNet || in.NetCents > r.maxNet) {
			return refuse(FieldMethod, "a pool takes assets above %d up to %d EUR without VAT", r.aboveNet/100, r.maxNet/100)
		}
	}
	return nil
}

func validateOpening(in Input) error {
	o := in.Opening
	if o.Year <= in.Acquired.Year() {
		return refuse(FieldOpeningYear, "after the year of purchase")
	}
	if o.ValueCents < 0 || o.ValueCents > in.CostCents {
		return refuse(FieldOpeningValue, "0 to the price")
	}
	var nothingLeft bool
	switch in.Method {
	case LowValue, OneYear:
		nothingLeft = true
	case Pool:
		r, _ := poolOf(in.Acquired.Year())
		nothingLeft = o.Year-in.Acquired.Year() >= r.years
	case Linear, Degressive:
		nothingLeft = in.lifeLeft() <= 0
	}
	if nothingLeft && o.ValueCents != 0 {
		return refuse(FieldOpeningValue, "0, because nothing is left to deduct")
	}
	return nil
}
