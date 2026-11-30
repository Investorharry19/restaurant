package httpapi

var supportedMenuCurrencies = map[string]struct{}{
	"AED": {},
	"AUD": {},
	"BDT": {},
	"BRL": {},
	"CAD": {},
	"CHF": {},
	"CZK": {},
	"DKK": {},
	"EGP": {},
	"EUR": {},
	"GBP": {},
	"GHS": {},
	"HKD": {},
	"IDR": {},
	"INR": {},
	"KES": {},
	"LKR": {},
	"MAD": {},
	"MYR": {},
	"NGN": {},
	"NOK": {},
	"NPR": {},
	"NZD": {},
	"PHP": {},
	"PKR": {},
	"PLN": {},
	"SAR": {},
	"SEK": {},
	"SGD": {},
	"THB": {},
	"TRY": {},
	"TWD": {},
	"UAH": {},
	"USD": {},
	"ZAR": {},
}

func supportedMenuCurrency(currencyCode string) bool {
	_, supported := supportedMenuCurrencies[currencyCode]
	return supported
}
