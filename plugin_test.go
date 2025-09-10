package enforced_tenant

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Mock AppContext for testing
type mockAppContext struct {
	tenantUID interface{}
}

func (m *mockAppContext) GetTenantUID(ctx context.Context) interface{} {
	return m.tenantUID
}

// Test models
type TestModel struct {
	ID        uint `gorm:"primarykey"`
	Name      string
	TenantUID string `gorm:"column:tenant_uid"`
}

type TestModelWithoutTenant struct {
	ID   uint `gorm:"primarykey"`
	Name string
}

type TestModelWithEncryption struct {
	ID                  uint `gorm:"primarykey"`
	Email               string
	EncryptedEmail      string `gorm:"column:encrypted_email"`
	EncryptionSettingID string `gorm:"column:encryption_setting_id"`
	TenantUID           string `gorm:"column:tenant_uid"`
}

func setupTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("Failed to connect database")
	}

	db.AutoMigrate(&TestModel{}, &TestModelWithoutTenant{}, &TestModelWithEncryption{})
	return db
}

// Tests for EnforcedTenantPlugin

func TestNewEnforcedTenantPlugin(t *testing.T) {
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := NewEnforcedTenantPlugin("tenant_uid", appContext)

	enforcedPlugin, ok := plugin.(*EnforcedTenantPlugin)
	if !ok {
		t.Fatal("Expected plugin to be of type *EnforcedTenantPlugin")
	}

	if enforcedPlugin.tenantUIDColumnName != "tenant_uid" {
		t.Errorf("Expected tenantUIDColumnName to be 'tenant_uid', got %s", enforcedPlugin.tenantUIDColumnName)
	}

	if enforcedPlugin.appContext != appContext {
		t.Error("Expected appContext to be set correctly")
	}
}

func TestEnforcedTenantPlugin_Name(t *testing.T) {
	plugin := &EnforcedTenantPlugin{}
	if plugin.Name() != "enforce-tenant-plugin" {
		t.Errorf("Expected plugin name to be 'enforce-tenant-plugin', got %s", plugin.Name())
	}
}

func TestEnforcedTenantPlugin_Initialize(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := NewEnforcedTenantPlugin("tenant_uid", appContext)

	err := plugin.Initialize(db)
	if err != nil {
		t.Errorf("Expected no error during initialization, got %v", err)
	}

	// Verify callback is registered
	callbacks := db.Callback().Query().Get("enforce_tenant:after_query")
	if callbacks == nil {
		t.Error("Expected callback to be registered")
	}
}

func TestEnforcedTenantPlugin_afterQuery_NoTenantUID(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: nil}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with a test model
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModel{})
	stmt.ReflectValue = reflect.ValueOf(TestModel{ID: 1, Name: "test", TenantUID: "tenant-123"})
	db.Statement = stmt

	plugin.afterQuery(db)

	// Should not set error when no tenant UID in context
	if db.Error != nil {
		t.Errorf("Expected no error when no tenant UID in context, got %v", db.Error)
	}
}

func TestEnforcedTenantPlugin_afterQuery_TenantColumnNotFound(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with a model that doesn't have tenant_uid column
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModelWithoutTenant{})
	stmt.ReflectValue = reflect.ValueOf(TestModelWithoutTenant{ID: 1, Name: "test"})
	db.Statement = stmt

	plugin.afterQuery(db)

	if db.Error != ErrTenantUIDColumnNotFound {
		t.Errorf("Expected ErrTenantUIDColumnNotFound, got %v", db.Error)
	}
}

func TestEnforcedTenantPlugin_afterQuery_SingleStruct_ValidTenant(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with a valid tenant UID
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModel{})
	stmt.ReflectValue = reflect.ValueOf(TestModel{ID: 1, Name: "test", TenantUID: "tenant-123"})
	db.Statement = stmt

	plugin.afterQuery(db)

	if db.Error != nil {
		t.Errorf("Expected no error for valid tenant, got %v", db.Error)
	}
}

func TestEnforcedTenantPlugin_afterQuery_SingleStruct_InvalidTenant(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with an invalid tenant UID
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModel{})
	stmt.ReflectValue = reflect.ValueOf(TestModel{ID: 1, Name: "test", TenantUID: "tenant-456"})
	db.Statement = stmt

	plugin.afterQuery(db)

	if db.Error == nil {
		t.Error("Expected error for invalid tenant")
	}

	if !errors.Is(db.Error, ErrTenantUIDNotMatched) {
		t.Errorf("Expected ErrTenantUIDNotMatched error, got %v", db.Error)
	}
}

func TestEnforcedTenantPlugin_afterQuery_Slice_ValidTenants(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with a slice of valid tenant UIDs
	models := []TestModel{
		{ID: 1, Name: "test1", TenantUID: "tenant-123"},
		{ID: 2, Name: "test2", TenantUID: "tenant-123"},
	}
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModel{})
	stmt.ReflectValue = reflect.ValueOf(models)
	db.Statement = stmt

	plugin.afterQuery(db)

	if db.Error != nil {
		t.Errorf("Expected no error for valid tenants slice, got %v", db.Error)
	}
}

func TestEnforcedTenantPlugin_afterQuery_Slice_InvalidTenant(t *testing.T) {
	db := setupTestDB()
	appContext := &mockAppContext{tenantUID: "tenant-123"}
	plugin := &EnforcedTenantPlugin{
		tenantUIDColumnName: "tenant_uid",
		appContext:          appContext,
	}

	// Set up DB statement with a slice containing an invalid tenant UID
	models := []TestModel{
		{ID: 1, Name: "test1", TenantUID: "tenant-123"},
		{ID: 2, Name: "test2", TenantUID: "tenant-456"},
	}
	stmt := &gorm.Statement{DB: db, Context: context.Background()}
	stmt.Parse(&TestModel{})
	stmt.ReflectValue = reflect.ValueOf(models)
	db.Statement = stmt

	plugin.afterQuery(db)

	if db.Error == nil {
		t.Error("Expected error for invalid tenant in slice")
	}

	if !errors.Is(db.Error, ErrTenantUIDNotMatched) {
		t.Errorf("Expected ErrTenantUIDNotMatched error, got %v", db.Error)
	}
}
