package domain

import "strconv"

// Money is carried everywhere as an integer count of paise in an int64. There
// is no float64 anywhere in this package on a money-named value: a rupee figure
// that has been through a float is a figure that cannot be reconciled against a
// customer's bill.

// QuantityScale is the fixed-point scale for quantities: quantities are carried
// as thousandths of a unit, so 1.250 hours is 1250.
const QuantityScale = 1000

// FormatINR renders paise as rupees with Indian digit grouping, e.g. 544500 ->
// "5,445.00" and 123456789 -> "12,34,567.89". It does not prefix a currency
// symbol; the caller decides whether to show one.
func FormatINR(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	rupees := paise / 100
	fraction := paise % 100

	out := groupIndian(strconv.FormatInt(rupees, 10)) + "." +
		string([]byte{byte('0' + fraction/10), byte('0' + fraction%10)})
	if neg {
		return "-" + out
	}
	return out
}

// FormatQuantity renders a quantity in thousandths as a plain decimal with
// three places, e.g. 2500 -> "2.500".
func FormatQuantity(milli int64) string {
	neg := milli < 0
	if neg {
		milli = -milli
	}
	whole := milli / QuantityScale
	frac := milli % QuantityScale
	out := strconv.FormatInt(whole, 10) + "." +
		string([]byte{
			byte('0' + frac/100),
			byte('0' + (frac/10)%10),
			byte('0' + frac%10),
		})
	if neg {
		return "-" + out
	}
	return out
}

// groupIndian inserts separators into a non-negative integer string: the last
// three digits, then groups of two.
func groupIndian(s string) string {
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]

	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}

	out := ""
	for _, p := range parts {
		out += p + ","
	}
	return out + tail
}
