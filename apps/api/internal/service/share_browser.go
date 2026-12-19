package service

import "strings"

// userAgentTokens map a User-Agent substring to a name. Order matters: Edge
// and Opera also say Chrome, and Chrome also says Safari.
var (
	browserTokens = [...]struct{ token, name string }{
		// The command-line client (Slice 8.2): "vaultly-cli/1.0.0 (Linux; amd64)".
		{"vaultly-cli/", "Vaultly CLI"},
		{"Edg/", "Edge"},
		{"OPR/", "Opera"},
		{"Firefox/", "Firefox"},
		{"Chrome/", "Chrome"},
		{"CriOS/", "Chrome"},
		{"FxiOS/", "Firefox"},
		{"Safari/", "Safari"},
		{"curl/", "curl"},
	}
	systemTokens = [...]struct{ token, name string }{
		{"Android", "Android"},
		{"iPhone", "iOS"},
		{"iPad", "iOS"},
		{"Windows", "Windows"},
		{"Mac OS X", "macOS"},
		{"Linux", "Linux"},
	}
)

// BrowserSummary describes a User-Agent in a few words ("Firefox on
// Linux"). It is a display aid for the creator, not a security signal.
func BrowserSummary(ua string) string {
	if ua == "" {
		return "Unknown browser"
	}
	browser := "Unknown browser"
	for i := range browserTokens {
		if strings.Contains(ua, browserTokens[i].token) {
			browser = browserTokens[i].name
			break
		}
	}
	for i := range systemTokens {
		if strings.Contains(ua, systemTokens[i].token) {
			return browser + " on " + systemTokens[i].name
		}
	}
	return browser
}
