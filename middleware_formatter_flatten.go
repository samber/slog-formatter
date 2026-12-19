package slogformatter

import (
	"context"

	"log/slog"

	"github.com/samber/lo"
	slogmulti "github.com/samber/slog-multi"
)

type FlattenFormatterMiddlewareOptions struct {
	// Ignore attribute path and therefore ignore attribute key prefix.
	// Some attribute keys may collide.
	IgnorePath bool
	// Separator between prefix and key.
	Separator string
	// Attribute key prefix.
	Prefix string
}

// NewFlattenFormatterMiddlewareOptions returns a formatter middleware that flatten attributes recursively.
func (o FlattenFormatterMiddlewareOptions) NewFlattenFormatterMiddlewareOptions() slogmulti.Middleware {
	return func(next slog.Handler) slog.Handler {
		return &FlattenFormatterMiddleware{
			next: next,
			option: FlattenFormatterMiddlewareOptions{
				IgnorePath: o.IgnorePath,
				Separator:  lo.Ternary(o.Separator == "", ".", o.Separator),
				Prefix:     o.Prefix,
			},
		}
	}
}

var _ slog.Handler = (*FlattenFormatterMiddleware)(nil)

type FlattenFormatterMiddleware struct {
	next   slog.Handler
	option FlattenFormatterMiddlewareOptions
}

// Implements slog.Handler
func (h *FlattenFormatterMiddleware) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Implements slog.Handler
func (h *FlattenFormatterMiddleware) Handle(ctx context.Context, record slog.Record) error {
	out := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		h.option.flatten(attr, func(a slog.Attr) { out.AddAttrs(a) })
		return true
	})
	return h.next.Handle(ctx, out)
}

// Implements slog.Handler
func (h *FlattenFormatterMiddleware) WithAttrs(attrs []slog.Attr) slog.Handler {
	flat := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		h.option.flatten(attr, func(a slog.Attr) { flat = append(flat, a) })
	}
	return &FlattenFormatterMiddleware{
		next:   h.next.WithAttrs(flat),
		option: h.option,
	}
}

// Implements slog.Handler
func (h *FlattenFormatterMiddleware) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	group := *h
	group.option.Prefix = h.option.key(name)
	return &group
}

func (o FlattenFormatterMiddlewareOptions) key(name string) string {
	if o.Prefix == "" || o.IgnorePath {
		return name
	}
	return o.Prefix + o.Separator + name
}

func (o FlattenFormatterMiddlewareOptions) flatten(attr slog.Attr, add func(slog.Attr)) {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return
	}
	if attr.Value.Kind() == slog.KindGroup {
		if attr.Key != "" {
			o.Prefix = o.key(attr.Key)
		}
		for _, child := range attr.Value.Group() {
			o.flatten(child, add)
		}
		return
	}
	attr.Key = o.key(attr.Key)
	add(attr)
}

// PrefixAttrKeys prefix attribute keys.
func PrefixAttrKeys(prefix string, attrs []slog.Attr) []slog.Attr {
	result := make([]slog.Attr, len(attrs))
	for i, item := range attrs {
		result[i] = slog.Attr{
			Key:   prefix + item.Key,
			Value: item.Value,
		}
	}
	return result
}

// FlattenAttrs flatten attributes recursively.
func FlattenAttrs(attrs []slog.Attr) []slog.Attr {
	output := make([]slog.Attr, 0, len(attrs))

	for _, attr := range attrs {
		switch attr.Value.Kind() {
		case slog.KindAny, slog.KindBool, slog.KindDuration, slog.KindFloat64, slog.KindInt64, slog.KindUint64, slog.KindString, slog.KindTime:
			output = append(output, attr)
		case slog.KindGroup:
			output = append(output, attr.Value.Group()...)
		case slog.KindLogValuer:
			output = append(output, slog.Any(attr.Key, attr.Value.Resolve().Any()))
		}
	}

	return output
}

// FlattenAttrsWithPrefix flatten attributes recursively, with prefix.
func FlattenAttrsWithPrefix(separator string, prefix string, attrs []slog.Attr) []slog.Attr {
	output := make([]slog.Attr, 0, len(attrs))

	for _, attr := range attrs {
		switch attr.Value.Kind() {
		case slog.KindAny, slog.KindBool, slog.KindDuration, slog.KindFloat64, slog.KindInt64, slog.KindUint64, slog.KindString, slog.KindTime:
			output = append(output, attr)
		case slog.KindGroup:
			output = append(output, PrefixAttrKeys(prefix+separator+attr.Key+separator, FlattenAttrsWithPrefix(separator, "", attr.Value.Group()))...)
		case slog.KindLogValuer:
			attr := slog.Any(attr.Key, attr.Value.Resolve().Any())
			output = append(output, FlattenAttrsWithPrefix(separator, prefix, []slog.Attr{attr})...)
		}
	}

	return output
}
