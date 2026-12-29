package budget

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"sarvam-hackathon26/server/internal/sarvam"
)

// Language is the language service as the intake uses it (intake.Language).
type Language interface {
	Transcribe(ctx context.Context, audio []byte, contentType string) (sarvam.Transcript, error)
	ChatJSON(ctx context.Context, model string, messages []sarvam.Message, schemaName string, schema json.RawMessage, maxTokens int, out any) error
	Translate(ctx context.Context, text, source, target string) (text2, detected string, err error)
	Speak(ctx context.Context, text, language string) ([]byte, error)
	Embed(ctx context.Context, inputs []string) ([][]float32, error)
}

// Metered is the language service with every call counted. Before a call it holds the call's
// estimated cost against the request's budget, and does not make the call when that would pass
// a cap (the caller gets *Exhausted). After a call that succeeded it records the cost; a call
// that failed costs nothing, unless the visitor hung up on it (see counts). A call made
// outside a metered request is refused (ErrNoMeter).
type Metered struct {
	Lang   Language
	Budget *Budget
}

// counts reports whether a call that has returned is charged: one that succeeded, and one that
// was abandoned because the visitor closed the connection while it ran. The service was sent
// the work and may well have done and billed it; if that were free, sending a request and
// hanging up at once would spend the account's credits without ever reaching a cap.
// A call that failed for any other reason, or ran out of time, costs nothing.
func counts(ctx context.Context, err error) bool {
	return err == nil || errors.Is(ctx.Err(), context.Canceled)
}

// hold reserves micro for one call. done(ok, actual) must be called when the call returns.
func (l Metered) hold(ctx context.Context, micro int64) (done func(ok bool, actual int64), err error) {
	m := From(ctx)
	if m == nil {
		return nil, ErrNoMeter
	}
	if err := m.Reserve(ctx, micro); err != nil {
		return nil, err
	}
	return func(ok bool, actual int64) {
		if ok {
			m.Settle(micro, actual)
		} else {
			m.Release(micro)
		}
	}, nil
}

func (l Metered) Transcribe(ctx context.Context, audio []byte, contentType string) (sarvam.Transcript, error) {
	cost := l.Budget.Prices(ctx).Speech(AudioSeconds(audio, contentType))
	done, err := l.hold(ctx, cost)
	if err != nil {
		return sarvam.Transcript{}, err
	}
	t, err := l.Lang.Transcribe(ctx, audio, contentType)
	done(counts(ctx, err), cost)
	return t, err
}

func (l Metered) Translate(ctx context.Context, text, source, target string) (string, string, error) {
	cost := l.Budget.Prices(ctx).Translate(Chars(text))
	done, err := l.hold(ctx, cost)
	if err != nil {
		return "", "", err
	}
	out, detected, err := l.Lang.Translate(ctx, text, source, target)
	done(counts(ctx, err), cost)
	return out, detected, err
}

func (l Metered) Speak(ctx context.Context, text, language string) ([]byte, error) {
	cost := l.Budget.Prices(ctx).Speak(Chars(text))
	done, err := l.hold(ctx, cost)
	if err != nil {
		return nil, err
	}
	audio, err := l.Lang.Speak(ctx, text, language)
	done(counts(ctx, err), cost)
	return audio, err
}

func (l Metered) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	tokens := 0
	for _, in := range inputs {
		tokens += Tokens(in)
	}
	cost := l.Budget.Prices(ctx).Embed(tokens)
	done, err := l.hold(ctx, cost)
	if err != nil {
		return nil, err
	}
	vecs, err := l.Lang.Embed(ctx, inputs)
	done(counts(ctx, err), cost)
	return vecs, err
}

// ChatJSON holds the most the call can cost (everything sent, plus maxTokens written). Afterwards
// it charges what the service says it used; when the service does not say, what was sent plus
// half of maxTokens. An answer the service produced but that could not be read was still billed
// by the service, so it is charged here too.
func (l Metered) ChatJSON(ctx context.Context, model string, messages []sarvam.Message, schemaName string, schema json.RawMessage, maxTokens int, out any) error {
	p := l.Budget.Prices(ctx)
	sent := Tokens(string(schema)) + 8
	for _, m := range messages {
		sent += Tokens(m.Content) + 4
	}
	most := p.Chat(sent, maxTokens)
	done, err := l.hold(ctx, most)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var in, written int
	var reported bool
	err = l.Lang.ChatJSON(sarvam.WithUsage(ctx, func(input, output int) {
		mu.Lock()
		in, written, reported = input, output, true
		mu.Unlock()
	}), model, messages, schemaName, schema, maxTokens, out)
	mu.Lock()
	defer mu.Unlock()
	switch {
	case reported && in+written > 0:
		done(true, p.Chat(in, written))
	case counts(ctx, err): // no token count came back: an answer without one, or the visitor hung up
		done(true, p.Chat(sent, maxTokens/2))
	default:
		done(false, 0)
	}
	return err
}
