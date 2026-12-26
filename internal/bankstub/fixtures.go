// SPDX-License-Identifier: Elastic-2.0

package bankstub

// The bank of the stub.
const (
	BankName    = "Stub Bank"
	BankCountry = "DE"
)

// The accounts by index, as AddTransaction takes them.
const (
	CurrentAccount = 0
	SavingsAccount = 1
)

// The invented data of the stub. IBANs have valid checksums. Tests look for these values in logs
// and errors.
const (
	CurrentIBAN  = "DE89370400440532013000"
	SavingsIBAN  = "DE02120300000000202051"
	EmployerIBAN = "DE02500105170137075030"
	ShopIBAN     = "DE02100500000054540402"
	LandlordIBAN = "DE02300209000106531065"

	CurrentName = "Stub Current Account"
	SavingsName = "Stub Savings Account"

	EmployerName = "Example Employer GmbH"
	ShopName     = "Example Grocery Market"
	LandlordName = "Example Housing Cooperative"
	CafeName     = "Example Corner Cafe"

	SalaryPurpose   = "Salary for the past month"
	RentPurpose     = "Rent for the flat"
	ShopPurpose     = "Card payment groceries"
	CoffeePurpose   = "Card payment coffee"
	SavingPurpose   = "Monthly saving"
	InterestPurpose = "Interest credit"

	SalaryAmount   = "2843.17"
	RentAmount     = "-912.40"
	ShopAmount     = "-47.83"
	CoffeeAmount   = "-3.95"
	PendingAmount  = "-18.62"
	SavingAmount   = "250.55"
	InterestAmount = "12.34"

	// GroceryCode is the merchant category code of grocery stores.
	GroceryCode = "5411"

	// DuplicateReference is shared by two distinct entries of the current account.
	DuplicateReference = "STUB-DUP-1"
)

// Sensitive returns every value that must never show in a log line or an error.
func Sensitive() []string {
	return []string{
		CurrentIBAN, SavingsIBAN, EmployerIBAN, ShopIBAN, LandlordIBAN,
		CurrentName, SavingsName, EmployerName, ShopName, LandlordName, CafeName,
		SalaryPurpose, RentPurpose, ShopPurpose, CoffeePurpose, SavingPurpose, InterestPurpose,
		SalaryAmount, "912.40", "47.83", "3.95", "18.62", SavingAmount, InterestAmount,
	}
}

// Entry is an entry of an account.
type Entry struct {
	// Reference can be empty.
	Reference string
	// DaysAgo counts back from the day the entry is added.
	DaysAgo int
	// Amount is a signed decimal with at most two places. Negative is spent.
	Amount           string
	Counterparty     string
	CounterpartyIBAN string
	Purpose          string
	// MerchantCode is the merchant category code of a card payment, or empty.
	MerchantCode string
	Pending      bool
}

func history() [2][]Entry {
	return [2][]Entry{
		CurrentAccount: {
			{Reference: "STUB-C-0", DaysAgo: 0, Amount: PendingAmount, Counterparty: ShopName, Purpose: ShopPurpose, MerchantCode: GroceryCode, Pending: true},
			{Reference: DuplicateReference, DaysAgo: 2, Amount: CoffeeAmount, Counterparty: CafeName, Purpose: CoffeePurpose},
			{Reference: DuplicateReference, DaysAgo: 2, Amount: CoffeeAmount, Counterparty: CafeName, Purpose: CoffeePurpose},
			{DaysAgo: 5, Amount: ShopAmount, Counterparty: ShopName, CounterpartyIBAN: ShopIBAN, Purpose: ShopPurpose, MerchantCode: GroceryCode},
			{Reference: "STUB-C-1", DaysAgo: 12, Amount: RentAmount, Counterparty: LandlordName, CounterpartyIBAN: LandlordIBAN, Purpose: RentPurpose},
			{Reference: "STUB-C-2", DaysAgo: 24, Amount: SalaryAmount, Counterparty: EmployerName, CounterpartyIBAN: EmployerIBAN, Purpose: SalaryPurpose},
			{Reference: "STUB-C-3", DaysAgo: 42, Amount: RentAmount, Counterparty: LandlordName, CounterpartyIBAN: LandlordIBAN, Purpose: RentPurpose},
			{Reference: "STUB-C-4", DaysAgo: 55, Amount: SalaryAmount, Counterparty: EmployerName, CounterpartyIBAN: EmployerIBAN, Purpose: SalaryPurpose},
		},
		SavingsAccount: {
			{Reference: "STUB-S-1", DaysAgo: 8, Amount: SavingAmount, CounterpartyIBAN: CurrentIBAN, Purpose: SavingPurpose},
			{Reference: "STUB-S-2", DaysAgo: 30, Amount: InterestAmount, Purpose: InterestPurpose},
			{Reference: "STUB-S-3", DaysAgo: 38, Amount: SavingAmount, CounterpartyIBAN: CurrentIBAN, Purpose: SavingPurpose},
		},
	}
}
