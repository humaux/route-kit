package windows

import "strings"

var ianaToWindows = map[string]string{
	"UTC":                 "UTC",
	"Etc/UTC":             "UTC",
	"Etc/GMT":             "UTC",
	"America/Los_Angeles": "Pacific Standard Time",
	"America/Vancouver":   "Pacific Standard Time",
	"America/Denver":      "Mountain Standard Time",
	"America/Phoenix":     "US Mountain Standard Time",
	"America/Chicago":     "Central Standard Time",
	"America/New_York":    "Eastern Standard Time",
	"America/Toronto":     "Eastern Standard Time",
	"America/Sao_Paulo":   "E. South America Standard Time",
	"Europe/London":       "GMT Standard Time",
	"Europe/Dublin":       "GMT Standard Time",
	"Europe/Amsterdam":    "W. Europe Standard Time",
	"Europe/Berlin":       "W. Europe Standard Time",
	"Europe/Zurich":       "W. Europe Standard Time",
	"Europe/Paris":        "Romance Standard Time",
	"Europe/Madrid":       "Romance Standard Time",
	"Europe/Warsaw":       "Central European Standard Time",
	"Europe/Stockholm":    "W. Europe Standard Time",
	"Europe/Helsinki":     "FLE Standard Time",
	"Europe/Istanbul":     "Turkey Standard Time",
	"Europe/Moscow":       "Russian Standard Time",
	"Asia/Dubai":          "Arabian Standard Time",
	"Asia/Kolkata":        "India Standard Time",
	"Asia/Bangkok":        "SE Asia Standard Time",
	"Asia/Singapore":      "Singapore Standard Time",
	"Asia/Kuala_Lumpur":   "Singapore Standard Time",
	"Asia/Hong_Kong":      "China Standard Time",
	"Asia/Shanghai":       "China Standard Time",
	"Asia/Taipei":         "Taipei Standard Time",
	"Asia/Tokyo":          "Tokyo Standard Time",
	"Asia/Seoul":          "Korea Standard Time",
	"Australia/Sydney":    "AUS Eastern Standard Time",
	"Australia/Melbourne": "AUS Eastern Standard Time",
	"Pacific/Auckland":    "New Zealand Standard Time",
}

var windowsToIANA = map[string]string{
	"UTC":                            "UTC",
	"Pacific Standard Time":          "America/Los_Angeles",
	"Mountain Standard Time":         "America/Denver",
	"US Mountain Standard Time":      "America/Phoenix",
	"Central Standard Time":          "America/Chicago",
	"Eastern Standard Time":          "America/New_York",
	"E. South America Standard Time": "America/Sao_Paulo",
	"GMT Standard Time":              "Europe/London",
	"W. Europe Standard Time":        "Europe/Berlin",
	"Romance Standard Time":          "Europe/Paris",
	"Central European Standard Time": "Europe/Warsaw",
	"FLE Standard Time":              "Europe/Helsinki",
	"Turkey Standard Time":           "Europe/Istanbul",
	"Russian Standard Time":          "Europe/Moscow",
	"Arabian Standard Time":          "Asia/Dubai",
	"India Standard Time":            "Asia/Kolkata",
	"SE Asia Standard Time":          "Asia/Bangkok",
	"Singapore Standard Time":        "Asia/Singapore",
	"China Standard Time":            "Asia/Shanghai",
	"Taipei Standard Time":           "Asia/Taipei",
	"Tokyo Standard Time":            "Asia/Tokyo",
	"Korea Standard Time":            "Asia/Seoul",
	"AUS Eastern Standard Time":      "Australia/Sydney",
	"New Zealand Standard Time":      "Pacific/Auckland",
}

func IANAToWindows(iana string) (string, bool) {
	v, ok := ianaToWindows[iana]
	return v, ok
}

func WindowsToIANA(win string) (string, bool) {
	v, ok := windowsToIANA[strings.TrimSuffix(strings.TrimSpace(win), "_dstoff")]
	return v, ok
}
