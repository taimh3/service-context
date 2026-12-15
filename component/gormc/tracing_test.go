package gormc

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func newTracedSQLite(t *testing.T, includeQueryVars bool) (*gormDB, *tracetest.InMemoryExporter) {
	t.Helper()

	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(t.Context())
	})

	dbComp := NewGormDB("db", "")
	dbComp.GormOpt.dbType = "sqlite"
	dbComp.GormOpt.dsn = "file:" + t.Name() + "?mode=memory&cache=shared"
	dbComp.GormOpt.logLevel = "info"
	// Keep one connection alive: a shared in-memory SQLite DB is dropped when its last connection closes.
	dbComp.GormOpt.maxOpenConnections = 1
	dbComp.GormOpt.maxIdleConnections = 1
	dbComp.GormOpt.isPluginOpenTelemetry = true
	dbComp.GormOpt.isPluginOpenTelemetryMetrics = false
	dbComp.GormOpt.isPluginOpenTelemetryQueryVars = includeQueryVars

	if err := dbComp.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
	if err := dbComp.GetDB().AutoMigrate(&sampleModel{}); err != nil {
		t.Fatalf("AutoMigrate error: %v", err)
	}
	exp.Reset()

	return dbComp, exp
}

func statementOf(t *testing.T, exp *tracetest.InMemoryExporter) string {
	t.Helper()
	var stmts []string
	for _, s := range exp.GetSpans() {
		for _, kv := range s.Attributes {
			if kv.Key == "db.statement" || kv.Key == "db.query.text" {
				stmts = append(stmts, kv.Value.AsString())
			}
		}
	}
	if len(stmts) == 0 {
		t.Fatal("expected a span with the SQL statement")
	}
	return strings.Join(stmts, "\n")
}

func TestTracingPluginExcludesQueryVarsByDefault(t *testing.T) {
	dbComp, exp := newTracedSQLite(t, false)

	// GetDB is called several times; the plugin must still be registered once.
	var found []sampleModel
	for range 3 {
		if err := dbComp.GetDB().Where("name = ?", "secret-value").Find(&found).Error; err != nil {
			t.Fatalf("query error: %v", err)
		}
	}

	if spans := exp.GetSpans(); len(spans) != 3 {
		t.Fatalf("expected 3 query spans (one per query), got %d", len(spans))
	}
	if stmt := statementOf(t, exp); strings.Contains(stmt, "secret-value") {
		t.Fatalf("query variables leaked into span: %s", stmt)
	}
}

func TestTracingPluginCanIncludeQueryVars(t *testing.T) {
	dbComp, exp := newTracedSQLite(t, true)

	var found []sampleModel
	if err := dbComp.GetDB().Where("name = ?", "visible-value").Find(&found).Error; err != nil {
		t.Fatalf("query error: %v", err)
	}
	if stmt := statementOf(t, exp); !strings.Contains(stmt, "visible-value") {
		t.Fatalf("expected query variables in span when enabled: %s", stmt)
	}
}
