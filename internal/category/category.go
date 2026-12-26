// SPDX-License-Identifier: Elastic-2.0

// Package category is the closed set of the categories of the bookkeeping. A key says what an
// amount is and is never renamed, because stored bookings hold it. It never holds a line number:
// the lines of the form Anlage EÜR change between years. The comments name the lines of 2025.
package category

import "slices"

// Kind says who books a category.
type Kind string

// The kinds. A derived category is never booked: it is summed from the tax of the lines. An asset is
// booked on an expense and is never a deduction: the register deducts it over the years. A
// depreciation category is never booked either: it is computed from the register. A manual category
// is never booked: a person enters its amount per year, because no money moves that a booking holds.
const (
	Income       Kind = "income"
	Expense      Kind = "expense"
	Derived      Kind = "derived"
	Asset        Kind = "asset"
	Depreciation Kind = "depreciation"
	Manual       Kind = "manual"
)

// Category is one of the set. SKR03 and SKR04 are the account numbers of these charts, empty as
// long as solobill has no DATEV export.
type Category struct {
	Key          string
	Kind         Kind
	SKR03, SKR04 string
}

// The income categories.
const (
	// SmallBusinessIncome is line 12.
	SmallBusinessIncome = "small_business_income"
	// TaxableIncome is line 15.
	TaxableIncome = "taxable_income"
	// TaxFreeIncome is line 16.
	TaxFreeIncome = "tax_free_income"
	// VATRefund is line 18.
	VATRefund = "vat_refund"
	// AssetSale is line 19.
	AssetSale = "asset_sale"
)

// AssetPurchase is the category of the purchase of an asset, which an expense books.
const AssetPurchase = "asset_purchase"

// The computed categories of the register of assets.
const (
	// IntangibleDepreciation is line 32.
	IntangibleDepreciation = "depreciation_intangible"
	// MovableDepreciation is line 33.
	MovableDepreciation = "depreciation_movable"
	// LowValueAssets is line 36.
	LowValueAssets = "low_value_assets"
	// PoolRelease is line 37.
	PoolRelease = "pool_release"
	// AssetRemainingValue is line 38.
	AssetRemainingValue = "asset_remaining_value"
)

// The categories no booking holds. The comments name the lines of 2025.
const (
	// VATReceived is line 17, summed from the tax of the income lines.
	VATReceived = "vat_received"
	// InputVAT is line 57, summed from the tax of the expense lines.
	InputVAT = "input_vat"
	// WithdrawalVAT is line 17, the VAT on private use.
	WithdrawalVAT = "withdrawal_vat"
	// PrivateCarUse is line 20.
	PrivateCarUse = "private_car_use"
	// OtherWithdrawals is line 21.
	OtherWithdrawals = "other_withdrawals"
	// MealAllowances is line 64.
	MealAllowances = "meal_allowances"
	// HomeOfficeLumpSum is line 65, the yearly lump sum of a home office.
	HomeOfficeLumpSum = "home_office_lump_sum"
	// HomeOfficeDayRate is line 66.
	HomeOfficeDayRate = "home_office_day_rate"
	// PrivateVehicleTrips is line 71.
	PrivateVehicleTrips = "private_vehicle_trips"
	// CommuteCosts is line 72, which the form subtracts.
	CommuteCosts = "commute_costs"
	// CommuteAllowance is line 73.
	CommuteAllowance = "commute_allowance"
)

var all = []Category{
	{Key: SmallBusinessIncome, Kind: Income},             // Line 12.
	{Key: TaxableIncome, Kind: Income},                   // Line 15.
	{Key: TaxFreeIncome, Kind: Income},                   // Line 16.
	{Key: VATRefund, Kind: Income},                       // Line 18.
	{Key: AssetSale, Kind: Income},                       // Line 19.
	{Key: VATReceived, Kind: Derived},                    // Line 17.
	{Key: InputVAT, Kind: Derived},                       // Line 57.
	{Key: "goods", Kind: Expense},                        // Line 27.
	{Key: "external_services", Kind: Expense},            // Line 29.
	{Key: "staff", Kind: Expense},                        // Line 30.
	{Key: "rent", Kind: Expense},                         // Line 39.
	{Key: "double_household", Kind: Expense},             // Line 40.
	{Key: "other_property_costs", Kind: Expense},         // Line 41.
	{Key: "telecommunication", Kind: Expense},            // Line 43.
	{Key: "travel", Kind: Expense},                       // Line 44.
	{Key: "training", Kind: Expense},                     // Line 45.
	{Key: "legal_and_tax_advice", Kind: Expense},         // Line 46.
	{Key: "equipment_leasing", Kind: Expense},            // Line 47.
	{Key: "maintenance", Kind: Expense},                  // Line 48.
	{Key: "fees_and_insurance", Kind: Expense},           // Line 49.
	{Key: "it_costs", Kind: Expense},                     // Line 50.
	{Key: "work_equipment", Kind: Expense},               // Line 51.
	{Key: "waste_disposal", Kind: Expense},               // Line 52.
	{Key: "packaging_and_transport", Kind: Expense},      // Line 53.
	{Key: "advertising", Kind: Expense},                  // Line 54.
	{Key: "interest_on_assets", Kind: Expense},           // Line 55.
	{Key: "other_interest", Kind: Expense},               // Line 56.
	{Key: "vat_payment", Kind: Expense},                  // Line 58.
	{Key: "other_expenses", Kind: Expense},               // Line 60.
	{Key: "gifts_non_deductible", Kind: Expense},         // Line 62.
	{Key: "gifts_deductible", Kind: Expense},             // Line 62.
	{Key: "meals_non_deductible", Kind: Expense},         // Line 63.
	{Key: "meals_deductible", Kind: Expense},             // Line 63.
	{Key: "home_office_non_deductible", Kind: Expense},   // Line 65.
	{Key: "home_office_deductible", Kind: Expense},       // Line 65.
	{Key: "other_limited_non_deductible", Kind: Expense}, // Line 67.
	{Key: "other_limited_deductible", Kind: Expense},     // Line 67.
	{Key: "car_leasing", Kind: Expense},                  // Line 68.
	{Key: "car_taxes_and_insurance", Kind: Expense},      // Line 69.
	{Key: "other_travel_costs", Kind: Expense},           // Line 70.
	{Key: AssetPurchase, Kind: Asset},
	{Key: IntangibleDepreciation, Kind: Depreciation}, // Line 32.
	{Key: MovableDepreciation, Kind: Depreciation},    // Line 33.
	{Key: LowValueAssets, Kind: Depreciation},         // Line 36.
	{Key: PoolRelease, Kind: Depreciation},            // Line 37.
	{Key: AssetRemainingValue, Kind: Depreciation},    // Line 38.
	{Key: WithdrawalVAT, Kind: Manual},                // Line 17.
	{Key: PrivateCarUse, Kind: Manual},                // Line 20.
	{Key: OtherWithdrawals, Kind: Manual},             // Line 21.
	{Key: MealAllowances, Kind: Manual},               // Line 64.
	{Key: HomeOfficeLumpSum, Kind: Manual},            // Line 65.
	{Key: HomeOfficeDayRate, Kind: Manual},            // Line 66.
	{Key: PrivateVehicleTrips, Kind: Manual},          // Line 71.
	{Key: CommuteCosts, Kind: Manual},                 // Line 72.
	{Key: CommuteAllowance, Kind: Manual},             // Line 73.
}

// All returns the categories.
func All() []Category { return slices.Clone(all) }

// Find returns the category of a key.
func Find(key string) (Category, bool) {
	i := slices.IndexFunc(all, func(c Category) bool { return c.Key == key })
	if i < 0 {
		return Category{}, false
	}
	return all[i], true
}
