package gst

import "sort"

// State is a GST state or union territory with its code, as printed on invoices ("Place of supply: 27, Maharashtra").
type State struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// states is the official GST state code list. 97 is for supplies to other territories.
var states = map[string]string{
	"01": "Jammu and Kashmir", "02": "Himachal Pradesh", "03": "Punjab", "04": "Chandigarh", "05": "Uttarakhand",
	"06": "Haryana", "07": "Delhi", "08": "Rajasthan", "09": "Uttar Pradesh", "10": "Bihar", "11": "Sikkim",
	"12": "Arunachal Pradesh", "13": "Nagaland", "14": "Manipur", "15": "Mizoram", "16": "Tripura", "17": "Meghalaya",
	"18": "Assam", "19": "West Bengal", "20": "Jharkhand", "21": "Odisha", "22": "Chhattisgarh", "23": "Madhya Pradesh",
	"24": "Gujarat", "26": "Dadra and Nagar Haveli and Daman and Diu", "27": "Maharashtra", "29": "Karnataka",
	"30": "Goa", "31": "Lakshadweep", "32": "Kerala", "33": "Tamil Nadu", "34": "Puducherry",
	"35": "Andaman and Nicobar Islands", "36": "Telangana", "37": "Andhra Pradesh", "38": "Ladakh", "97": "Other Territory",
}

// KnownState reports whether code is a GST state code.
func KnownState(code string) bool {
	_, ok := states[code]
	return ok
}

// StateName is the name for a code, or "" when the code is unknown.
func StateName(code string) string { return states[code] }

// States lists every state in code order, for the state pickers.
func States() []State {
	out := make([]State, 0, len(states))
	for c, n := range states {
		out = append(out, State{Code: c, Name: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}
