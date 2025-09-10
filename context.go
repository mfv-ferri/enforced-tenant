package enforced_tenant

import "context"

type AppContext interface {
	GetTenantUID(ctx context.Context) interface{}
}
