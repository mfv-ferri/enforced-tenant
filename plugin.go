package enforced_tenant

import (
	"fmt"
	"reflect"

	"gorm.io/gorm"
)

func NewEnforcedTenantPlugin(tenantUIDColumnName string, appContext AppContext) gorm.Plugin {
	return &EnforcedTenantPlugin{
		tenantUIDColumnName: tenantUIDColumnName,
		appContext:          appContext,
	}
}

type EnforcedTenantPlugin struct {
	tenantUIDColumnName string
	appContext          AppContext
}

func (e EnforcedTenantPlugin) Name() string {
	return "enforce-tenant-plugin"
}

func (e *EnforcedTenantPlugin) Initialize(db *gorm.DB) error {
	queryCallback := db.Callback().Query()
	queryCallback.After("gorm:query").Register("enforce_tenant:after_query", e.afterQuery)
	return nil
}

func (e *EnforcedTenantPlugin) afterQuery(db *gorm.DB) {
	tenantUID := e.appContext.GetTenantUID(db.Statement.Context)
	if tenantUID == nil {
		return
	}

	tenantUIDField := db.Statement.Schema.LookUpField(e.tenantUIDColumnName)
	if tenantUIDField == nil {
		db.Error = ErrTenantUIDColumnNotFound
		return
	}

	switch db.Statement.ReflectValue.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < db.Statement.ReflectValue.Len(); i++ {
			value, isZero := tenantUIDField.ValueOf(db.Statement.Context, db.Statement.ReflectValue.Index(i))
			if isZero || value != tenantUID {
				db.Error = fmt.Errorf("%w, context: %v, value: %v", ErrTenantUIDNotMatched, tenantUID, value)
				return
			}
		}
	case reflect.Struct:
		value, isZero := tenantUIDField.ValueOf(db.Statement.Context, db.Statement.ReflectValue)
		if isZero || value != tenantUID {
			db.Error = fmt.Errorf("%w, context: %v, value: %v", ErrTenantUIDNotMatched, tenantUID, value)
			return
		}
	default:
	}
}
