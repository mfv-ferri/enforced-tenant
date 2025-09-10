package enforced_tenant

import "errors"

var (
	ErrTenantUIDColumnNotFound = errors.New("tenantUID column not found")
	ErrTenantUIDNotMatched     = errors.New("tenantUID is not matched")
)
