package otelc

import (
	"context"
	"errors"
	"log/slog"
)

// fanoutHandler sends every record to all handlers that accept its level.
type fanoutHandler struct {
	handlers []slog.Handler
}

func newFanoutHandler(handlers ...slog.Handler) slog.Handler {
	return &fanoutHandler{handlers: handlers}
}

func (f *fanoutHandler) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range f.handlers {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (f *fanoutHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range f.handlers {
		if h.Enabled(ctx, r.Level) {
			if err := h.Handle(ctx, r.Clone()); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (f *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		hs[i] = h.WithAttrs(attrs)
	}
	return &fanoutHandler{handlers: hs}
}

func (f *fanoutHandler) WithGroup(name string) slog.Handler {
	hs := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		hs[i] = h.WithGroup(name)
	}
	return &fanoutHandler{handlers: hs}
}

// levelGateHandler only enables levels that gate enables, so the OTLP export
// follows the configured stdout log level.
type levelGateHandler struct {
	slog.Handler
	gate slog.Handler
}

func (h *levelGateHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.gate.Enabled(ctx, l) && h.Handler.Enabled(ctx, l)
}

func (h *levelGateHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &levelGateHandler{Handler: h.Handler.WithAttrs(attrs), gate: h.gate}
}

func (h *levelGateHandler) WithGroup(name string) slog.Handler {
	return &levelGateHandler{Handler: h.Handler.WithGroup(name), gate: h.gate}
}
