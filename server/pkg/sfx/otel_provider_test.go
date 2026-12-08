package sfx

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestNewTracerProviderExportsSpanOnce(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider, err := newTracerProvider(AppIdentity{AppName: "test"}, exporter)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = provider.Shutdown(context.Background())
	})

	ctx := context.Background()
	_, span := provider.Tracer("test").Start(ctx, "operation")
	span.End()
	if err := provider.ForceFlush(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(exporter.GetSpans()); got != 1 {
		t.Fatalf("exported spans = %d, want 1", got)
	}
	if err := provider.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}
