package mobile

import (
	"regexp"
	"strings"

	"github.com/d8a-tech/dd2/v2/pkg/clienthints"
)

// Pre-compiled regexes for heuristics (compiled once at package init).
var (
	reDesktopFragment = regexp.MustCompile(`(?i)(?:Windows (?:NT|IoT)|X11; (?:Linux|CrOS) x86_64|Macintosh; Intel Mac OS X)`)

	// Exclusion patterns: if present, it's NOT a desktop (even if desktop fragment matches)
	// CE-HTML, Mozilla/, Android, Tablet, Mobile, iPhone, Windows Phone, etc.
	reDesktopExclude = regexp.MustCompile(`(?i)CE-HTML| Mozilla/|Andr[o0]id|Tablet|Mobile|iPhone|Windows Phone|ricoh|OculusBrowser|PicoBrowser|Lenovo|compatible; MSIE|Trident/|Tesla/|XBOX|FBMD/|ARM; ?(?:[^)]+)|Steam`)

	// Client hints fragment: the reduced Android UA ("Android 10; K") Chromium sends for privacy,
	// or a UA whose model was replaced by a random ten character ID.
	reClientHintsFragment = regexp.MustCompile(`(?i)Android (?:1[0-7][.\d]*; (?:K(?: Build/|[;)])|[A-Za-z0-9]{10}; U;.+)|1[0-7]\)) AppleWebKit`)

	// The replaced fragments are case-sensitive, as in PHP.
	reRestoreAndroid = regexp.MustCompile(`Android (?:10[.\d]*; K|1[1-7])`)
	restoreDesktop   = []string{"X11; Linux x86_64", "Windows NT 10.0; Win64; x64"}
)

// HasDesktopFragment returns true if the user agent appears to be from a desktop browser.
// When true, mobile device parsing should be skipped entirely.
//
// PHP: AbstractDeviceParser::hasDesktopFragment()
func HasDesktopFragment(ua string) bool {
	// Must have a Windows, X11 or Macintosh fragment
	if !reDesktopFragment.MatchString(ua) {
		return false
	}

	// But must NOT have any exclusion patterns (Android, Mobile, XBOX, etc.)
	return !reDesktopExclude.MatchString(ua)
}

// HasClientHintsFragment returns true if the user agent uses the Android client hints format.
// This is detected by the "Android 10+; K" pattern that Chromium uses for privacy.
//
// Special case: Telegram-Android spoofs this pattern, so we exclude it.
//
// PHP: AbstractDeviceParser::hasUserAgentClientHintsFragment()
func HasClientHintsFragment(ua string) bool {
	if !reClientHintsFragment.MatchString(ua) {
		return false
	}

	// Telegram-Android lies about client hints, exclude it
	return !strings.Contains(strings.ToLower(ua), "telegram-android/")
}

// RestoreUserAgent injects client hints data (device model, OS version) back into the UA string.
// This allows YAML regex patterns to match against the reconstructed UA.
//
// PHP: AbstractDeviceParser::restoreUserAgentFromClientHints()
func RestoreUserAgent(ua string, ch *clienthints.ClientHints) string {
	if ch == nil {
		return ua
	}

	model := ch.GetModel()
	if model == "" {
		return ua
	}

	// Get OS version from client hints (or default to "10")
	osVersion := ch.GetOperatingSystemVersion()
	if osVersion == "" {
		osVersion = "10"
	}

	// For Android with client hints, replace "Android 10; K" with "Android {version}; {model}"
	if HasClientHintsFragment(ua) {
		replacement := "Android " + osVersion + "; " + model
		return reRestoreAndroid.ReplaceAllLiteralString(ua, replacement)
	}

	// For Desktop with client hints, inject the model after the platform
	if HasDesktopFragment(ua) {
		for _, platform := range restoreDesktop {
			ua = strings.ReplaceAll(ua, platform, platform+"; "+model)
		}
	}

	return ua
}

// ClientHintFormFactors maps client hint form factors to device types.
// Used when client hints provide explicit device type information.
//
// PHP: AbstractDeviceParser::$clientHintFormFactorsMapping
var ClientHintFormFactors = map[string]string{
	"automotive": "car browser",
	"xr":         "wearable",
	"watch":      "wearable",
	"mobile":     "smartphone",
	"tablet":     "tablet",
	"desktop":    "desktop",
	"eink":       "tablet", // E-readers treated as tablets
}

// GetDeviceTypeFromFormFactor returns the device type for a client hints form factor.
// Returns empty string if the form factor is not recognized.
func GetDeviceTypeFromFormFactor(formFactor string) string {
	return ClientHintFormFactors[strings.ToLower(formFactor)]
}
