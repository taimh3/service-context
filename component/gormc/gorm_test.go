package gormc

import (
	"context"
	"flag"
	"testing"
)

type sampleModel struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:255"`
}

func TestGormDBTypeParsing(t *testing.T) {
	tests := []struct {
		input    string
		expected GormDBType
	}{
		{"mysql", GormDBTypeMySQL},
		{"MySQL", GormDBTypeMySQL},
		{"postgres", GormDBTypePostgres},
		{"POSTGRES", GormDBTypePostgres},
		{"sqlite", GormDBTypeSQLite},
		{"SQLite", GormDBTypeSQLite},
		{"mssql", GormDBTypeMSSQL},
		{"unknown", GormDBTypeNotSupported},
	}

	for _, tc := range tests {
		got := getDBType(tc.input)
		if got != tc.expected {
			t.Errorf("getDBType(%s): expected %v, got %v", tc.input, tc.expected, got)
		}
	}
}

func TestGormComponentLifecycleWithSQLite(t *testing.T) {
	dbComp := New("db")
	if dbComp.ID() != "db" {
		t.Fatalf("expected ID 'db', got '%s'", dbComp.ID())
	}

	dbComp.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))

	dbComp.driver = "sqlite"
	dbComp.dsn = "file::memory:?cache=shared"
	dbComp.logLevel = "debug"
	dbComp.otel = false

	if err := dbComp.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}

	db := dbComp.GetDB()
	if db == nil {
		t.Fatal("expected non-nil *gorm.DB")
	}

	// Auto-migrate test table
	if err := db.AutoMigrate(&sampleModel{}); err != nil {
		t.Fatalf("AutoMigrate error: %v", err)
	}

	// Create record
	item := sampleModel{Name: "test-item"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("Create error: %v", err)
	}

	// Read record
	var found sampleModel
	if err := db.First(&found, item.ID).Error; err != nil {
		t.Fatalf("First error: %v", err)
	}
	if found.Name != "test-item" {
		t.Fatalf("expected name 'test-item', got '%s'", found.Name)
	}

	if err := dbComp.Stop(context.Background()); err != nil {
		t.Fatalf("Stop error: %v", err)
	}
}

func TestGormComponentUnsupportedDB(t *testing.T) {
	dbComp := New("db")
	dbComp.driver = "unsupported-driver"
	if err := dbComp.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected error for unsupported db type")
	}
}

func TestGormComponentInvalidLogLevelAndNilGetDB(t *testing.T) {
	c := New("db", WithDriver("sqlite"), WithLogLevel("verbose"))
	if c.GetDB() != nil {
		t.Fatal("expected GetDB to return nil before Activate")
	}
	if err := c.Activate(context.Background(), nil); err == nil {
		t.Fatal("expected error for invalid log level")
	}
}

func activateSQLite(t *testing.T, opts ...Option) *Component {
	t.Helper()
	c := New("db", append([]Option{WithDriver("sqlite"), WithDSN("file:" + t.Name() + "?mode=memory&cache=shared")}, opts...)...)
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if err := c.Activate(context.Background(), nil); err != nil {
		t.Fatalf("Activate error: %v", err)
	}
	t.Cleanup(func() { _ = c.Stop(context.Background()) })
	return c
}

func TestOptionsSurviveInitFlags(t *testing.T) {
	c := New("db", WithDriver("sqlite"), WithMaxOpenConns(7))
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if c.driver != "sqlite" || c.maxOpenConns != 7 {
		t.Fatalf("options overwritten by flag defaults: driver=%q maxOpen=%d", c.driver, c.maxOpenConns)
	}
}

func TestSkipDefaultTransactionFlag(t *testing.T) {
	c := activateSQLite(t)
	if c.GetDB().SkipDefaultTransaction {
		t.Fatal("default must keep GORM's default transaction")
	}

	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	c2 := New("db", WithDriver("sqlite"), WithDSN("file:skip?mode=memory&cache=shared"))
	c2.InitFlags(fs)
	if err := fs.Parse([]string{"-db-skip-default-transaction"}); err != nil {
		t.Fatal(err)
	}
	if err := c2.Activate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c2.Stop(context.Background()) }()
	if !c2.GetDB().SkipDefaultTransaction {
		t.Fatal("-db-skip-default-transaction must skip the default transaction")
	}
}

func TestPoolAppliedInDebugMode(t *testing.T) {
	c := activateSQLite(t, WithLogLevel("debug"), WithMaxOpenConns(3))
	if got := c.sqlDB.Stats().MaxOpenConnections; got != 3 {
		t.Fatalf("expected MaxOpenConnections 3 in debug mode, got %d", got)
	}
}

func TestStopClosesDB(t *testing.T) {
	c := New("db", WithDriver("sqlite"), WithDSN("file:stop?mode=memory&cache=shared"))
	c.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
	if err := c.Activate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	sqlDB := c.sqlDB
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Ping(); err == nil {
		t.Fatal("expected closed DB after Stop")
	}
}
