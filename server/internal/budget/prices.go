package budget

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode/utf8"

	"sarvam-hackathon26/server/internal/settings"
)

// THE PRICE TABLE. What one call to Sarvam costs, used to ESTIMATE what each visitor has spent.
//
// Source: https://www.sarvam.ai/api-pricing and
//
//	https://docs.sarvam.ai/api-reference-docs/getting-started/pricing
//
// Read on 29 December 2026. Pay-as-you-go prices, before GST. 1 credit = Rs 1.
//
//	Speech to text  (saaras:v4)                 Rs 0.49 a minute of audio, billed by the second
//	Chat            (sarvam-105b)               Rs 10 a million input tokens, Rs 25 a million output tokens
//	Translation     (mayura:v1, sarvam-translate:v1)  Rs 2.00 a thousand characters
//	Text to speech  (bulbul:v3, the model used when none is named, as in sarvam.Speak)
//	                                            Rs 3.00 a thousand characters (bulbul:v4-flash is Rs 2.00)
//	Embeddings      (embeddinggemma-2)          Rs 2 a million input tokens
//
// Not confirmed on those pages: that the price is the same for each model within a service, and
// whether the chat model's reasoning tokens are billed as output. The figures are estimates for
// budgeting; the invoice is Sarvam's.
//
// Each price is also a setting, so an administrator can correct one without a new build
// (PUT /admin/settings/<key>). Settings hold whole numbers, so prices are written in
// THOUSANDTHS of a credit: 490 means Rs 0.49.
const (
	KeyVisitor    = "budget_visitor_credits"
	KeyAddressDay = "budget_address_daily_credits"
	KeySiteDay    = "budget_site_daily_credits"

	keySTT       = "price_stt_minute"
	keyChatIn    = "price_chat_input_mtok"
	keyChatOut   = "price_chat_output_mtok"
	keyTranslate = "price_translate_kchar"
	keyTTS       = "price_tts_kchar"
	keyEmbed     = "price_embed_mtok"
)

func init() {
	price := func(key, about string, def int) settings.Setting {
		return settings.Setting{Key: key, About: "Price estimate, in thousandths of a credit (1 credit = Rs 1): " + about, Default: def, Min: 1, Max: 1_000_000, Private: true}
	}
	settings.Register(
		settings.Setting{
			Key:     KeyVisitor,
			About:   "Spending budget: how many Sarvam credits (1 credit = Rs 1) one visitor's browser may use in total on voice input, sentence search, translation and read-aloud. Counted over the retention period. 0 turns this cap off.",
			Default: 5, Min: 1, Max: 100_000, Off: true,
		},
		settings.Setting{
			Key:     KeyAddressDay,
			About:   "Spending budget: how many credits one network address may use in a day (India time), across all browsers behind it. Looser than the visitor budget because many mobile users share an address. 0 turns this cap off.",
			Default: 50, Min: 1, Max: 100_000, Off: true, Private: true,
		},
		settings.Setting{
			Key:     KeySiteDay,
			About:   "Spending budget: how many credits the whole site may use in a day (India time). When it is reached the paid features stop for everyone until midnight. 0 turns this cap off.",
			Default: 200, Min: 1, Max: 1_000_000, Off: true, Private: true,
		},
		price(keySTT, "one minute of speech turned into text", 490),
		price(keyChatIn, "one million tokens sent to the chat model", 10_000),
		price(keyChatOut, "one million tokens written by the chat model", 25_000),
		price(keyTranslate, "one thousand characters translated", 2_000),
		price(keyTTS, "one thousand characters read aloud", 3_000),
		price(keyEmbed, "one million tokens embedded for search by meaning", 2_000),
	)
}

// Micro is one credit in the unit everything here counts in: millionths of a credit.
// (One embedding of a short phrase costs about 20 of them; whole paise would round it to nothing.)
const Micro = 1_000_000

// Prices are the price table in thousandths of a credit, as read from the settings.
type Prices struct {
	STTMinute, ChatInMTok, ChatOutMTok, TranslateKChar, TTSKChar, EmbedMTok int64
}

// Limits are the three caps in micro-credits. 0 means that cap is off.
type Limits struct {
	Visitor, AddressDay, SiteDay int64
}

func defaults() map[string]int {
	out := map[string]int{}
	for _, s := range settings.All {
		out[s.Key] = s.Default
	}
	return out
}

func pricesFrom(v map[string]int) Prices {
	return Prices{int64(v[keySTT]), int64(v[keyChatIn]), int64(v[keyChatOut]), int64(v[keyTranslate]), int64(v[keyTTS]), int64(v[keyEmbed])}
}

func limitsFrom(v map[string]int) Limits {
	return Limits{int64(v[KeyVisitor]) * Micro, int64(v[KeyAddressDay]) * Micro, int64(v[KeySiteDay]) * Micro}
}

// The estimates. Each returns micro-credits, rounded up.

// Speech: audio seconds at the per-minute price.
func (p Prices) Speech(seconds float64) int64 {
	return int64(math.Ceil(seconds * float64(p.STTMinute) * 1000 / 60))
}

// Translate: characters at the per-thousand price.
func (p Prices) Translate(chars int) int64 { return int64(chars) * p.TranslateKChar }

// Speak: characters read aloud at the per-thousand price.
func (p Prices) Speak(chars int) int64 { return int64(chars) * p.TTSKChar }

// Chat: tokens in and out at the per-million prices.
func (p Prices) Chat(in, out int) int64 {
	return ceilDiv(int64(in)*p.ChatInMTok+int64(out)*p.ChatOutMTok, 1000)
}

// Embed: tokens at the per-million price.
func (p Prices) Embed(tokens int) int64 { return ceilDiv(int64(tokens)*p.EmbedMTok, 1000) }

func ceilDiv(a, b int64) int64 { return (a + b - 1) / b }

// Chars counts what the translation and speech services bill by.
func Chars(s string) int { return utf8.RuneCountInString(s) }

// Tokens estimates how many tokens a text is. The service reports the real number for chat
// (sarvam.WithUsage) and that is used when it does; this is the fallback and the figure used to
// hold budget before a call. One token for every three bytes is on the high side for English
// (about four letters a token) and about one token a letter for Indian scripts.
func Tokens(s string) int { return (len(s) + 2) / 3 }

// The longest clip the speech service takes in one request, and the lowest bitrate a browser's
// recorder is assumed to use. Compressed audio does not say how long it is without being
// decoded, so its length is estimated from its size at this bitrate: a recording at a higher
// bitrate is counted as longer than it was, never shorter. (Browsers record speech at roughly
// 24 to 128 kbit/s; a WAV file says its exact length and is not estimated.)
const (
	maxClipSeconds  = 30.0
	assumedBitsASec = 24_000
)

// AudioSeconds estimates the length of a recording.
//
// A plain (uncompressed) WAV file's length is worked out from the three numbers a decoder
// plays it by (samples a second, channels, bits a sample), not from the header's own "bytes a
// second" field: decoders ignore that field, so a sender could write a huge number there and
// have a 30-second clip counted as one second. The header is believed only when it is the
// ordinary kind (the format block first, plain PCM or float samples) and its numbers are ones
// speech is recorded at (8 kHz 8-bit mono up to 48 kHz 32-bit stereo). Any other WAV is
// counted by its size, like compressed audio.
func AudioSeconds(audio []byte, contentType string) float64 {
	secs := float64(len(audio)) * 8 / assumedBitsASec
	if strings.Contains(contentType, "wav") && len(audio) >= 44 && string(audio[:4]) == "RIFF" && string(audio[8:16]) == "WAVEfmt " {
		format := binary.LittleEndian.Uint16(audio[20:22]) // 1: PCM, 3: float
		channels := uint64(binary.LittleEndian.Uint16(audio[22:24]))
		samples := uint64(binary.LittleEndian.Uint32(audio[24:28]))
		bits := uint64(binary.LittleEndian.Uint16(audio[34:36]))
		if rate := samples * channels * bits / 8; (format == 1 || format == 3) && rate >= 8000 && rate <= 384_000 { // bytes of sound a second
			secs = float64(len(audio)-44) / float64(rate)
		}
	}
	return math.Min(math.Max(secs, 1), maxClipSeconds)
}
