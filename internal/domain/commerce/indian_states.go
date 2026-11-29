package commerce

import (
	"regexp"
	"sort"
	"strings"
)

var (
	indianPINPattern  = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	indianGSTPattern  = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z]{1}[1-9A-Z]{1}Z[0-9A-Z]{1}$`)
	indianIFSCPattern = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)
)

// IsValidIndianPostalCode reports whether pin is a valid 6-digit Indian PIN code.
func IsValidIndianPostalCode(pin string) bool {
	return indianPINPattern.MatchString(strings.TrimSpace(pin))
}

// IsValidGSTIN reports whether gstin matches the standard 15-character Indian GSTIN format.
func IsValidGSTIN(gstin string) bool {
	return indianGSTPattern.MatchString(strings.ToUpper(strings.TrimSpace(gstin)))
}

// IsValidIFSC reports whether ifsc matches the standard 11-character Indian IFSC format.
func IsValidIFSC(ifsc string) bool {
	return indianIFSCPattern.MatchString(strings.ToUpper(strings.TrimSpace(ifsc)))
}

func IndianStateCode(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	abbreviations := map[string]string{"jk": "01", "hp": "02", "pb": "03", "ch": "04", "uk": "05", "hr": "06", "dl": "07", "rj": "08", "up": "09", "br": "10", "sk": "11", "ar": "12", "nl": "13", "mn": "14", "mz": "15", "tr": "16", "ml": "17", "as": "18", "wb": "19", "jh": "20", "od": "21", "ct": "22", "mp": "23", "gj": "24", "dn": "26", "mh": "27", "ka": "29", "ga": "30", "ld": "31", "kl": "32", "tn": "33", "py": "34", "an": "35", "ts": "36", "ap": "37", "la": "38"}
	if code := abbreviations[s]; code != "" {
		return code
	}
	states := indianStateNames
	for _, code := range states {
		if s == code {
			return code
		}
	}
	return states[s]
}
func ValidIndianStateCode(code string) bool { return code != "" && IndianStateCode(code) == code }

var indianStateNames = map[string]string{"jammu and kashmir": "01", "himachal pradesh": "02", "punjab": "03", "chandigarh": "04", "uttarakhand": "05", "haryana": "06", "delhi": "07", "rajasthan": "08", "uttar pradesh": "09", "bihar": "10", "sikkim": "11", "arunachal pradesh": "12", "nagaland": "13", "manipur": "14", "mizoram": "15", "tripura": "16", "meghalaya": "17", "assam": "18", "west bengal": "19", "jharkhand": "20", "odisha": "21", "chhattisgarh": "22", "madhya pradesh": "23", "gujarat": "24", "dadra and nagar haveli and daman and diu": "26", "maharashtra": "27", "karnataka": "29", "goa": "30", "lakshadweep": "31", "kerala": "32", "tamil nadu": "33", "puducherry": "34", "andaman and nicobar islands": "35", "telangana": "36", "andhra pradesh": "37", "ladakh": "38"}

type IndianState struct{ Code, Name string }

// NormalizeIndianState maps known names, abbreviations, or GST state codes
// back to the canonical English state/UT name while preserving unknown trimmed text.
func NormalizeIndianState(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	code := IndianStateCode(trimmed)
	if code == "" {
		return trimmed
	}
	for _, st := range IndianStates() {
		if st.Code == code {
			return st.Name
		}
	}
	return trimmed
}

// IndianStates is the shared selector catalog for supported invoice state codes.
func IndianStates() []IndianState {
	out := make([]IndianState, 0, len(indianStateNames))
	for name, code := range indianStateNames {
		out = append(out, IndianState{Code: code, Name: strings.Title(name)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
