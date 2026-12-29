package visitor

import "strings"

// Device is what a User-Agent string says about the device, in a few fixed words.
// Nothing else is worked out from the request: no canvas, fonts, plugins or other fingerprint.
type Device struct {
	Class   string // phone, tablet, desktop, bot or unknown
	OS      string
	Browser string
}

// ParseUA reads a User-Agent string. It is deliberately coarse: enough to say "Android phone,
// Chrome", which is all the analytics and the budget ledger use.
func ParseUA(ua string) Device {
	s := strings.ToLower(ua)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(s, w) {
				return true
			}
		}
		return false
	}
	d := Device{Class: "desktop", OS: "other", Browser: "other"}
	if strings.TrimSpace(s) == "" {
		return Device{Class: "unknown", OS: "unknown", Browser: "unknown"}
	}
	switch {
	case has("windows phone"):
		d.OS = "Windows Phone"
	case has("kaios"):
		d.OS = "KaiOS"
	case has("android"):
		d.OS = "Android"
	case has("iphone", "ipad", "ipod"):
		d.OS = "iOS"
	case has("cros"):
		d.OS = "ChromeOS"
	case has("windows"):
		d.OS = "Windows"
	case has("mac os x", "macintosh"):
		d.OS = "macOS"
	case has("linux", "x11"):
		d.OS = "Linux"
	}
	switch {
	case has("fban/", "fbav/", "fb_iab"):
		d.Browser = "Facebook app"
	case has("instagram"):
		d.Browser = "Instagram app"
	case has("whatsapp"):
		d.Browser = "WhatsApp"
	case has("edg/", "edga/", "edgios/", "edge/"):
		d.Browser = "Edge"
	case has("opr/", "opera", "opt/"):
		d.Browser = "Opera"
	case has("samsungbrowser"):
		d.Browser = "Samsung Internet"
	case has("ucbrowser"):
		d.Browser = "UC Browser"
	case has("miuibrowser"):
		d.Browser = "Mi Browser"
	case has("fxios", "firefox"):
		d.Browser = "Firefox"
	case has("crios", "chrome", "chromium"):
		d.Browser = "Chrome"
	case has("safari"):
		d.Browser = "Safari"
	}
	switch {
	case has("bot", "crawl", "spider", "slurp", "headless", "curl/", "wget/", "python-", "go-http-client", "okhttp", "httpclient", "lighthouse"):
		d.Class = "bot"
	case has("ipad", "tablet") || (has("android") && !has("mobile")):
		d.Class = "tablet"
	case has("mobi", "iphone", "ipod", "kaios", "windows phone", "android"):
		d.Class = "phone"
	}
	return d
}
