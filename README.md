# Enforced Tenant Plugin for GORM

A GORM plugin that enforces tenant isolation by validating that query results only contain records belonging to the current tenant context. This plugin helps prevent data leakage in multi-tenant applications by automatically checking tenant ownership after database queries.

## Features

- **Automatic Tenant Validation**: Validates tenant ownership for all query results
- **Multi-Type Support**: Works with single structs, slices, and arrays
- **Flexible Configuration**: Configurable tenant UID column name
- **Context-Aware**: Integrates with your application's context management
- **Error Handling**: Clear error messages for debugging tenant issues

## Installation

```bash
go get github.com/mfv-ferri/enforced-tenant
```

## Quick Start

### 1. Implement the AppContext Interface

First, implement the `AppContext` interface in your application:

```go
package main

import (
    "context"
)

// tenantUIDKey is used as the key type for storing and retrieving the tenant UID in context.Context.
// Using a unique struct type helps avoid key collisions in context values.
type tenantUIDKey struct {}

type MyAppContext struct {
    // Your application context implementation
}

func (ctx *MyAppContext) GetTenantUID(c context.Context) interface{} {
    // Extract tenant UID from your context
    // This could come from JWT claims, session, etc.
    if tenantID, ok := c.Value(tenantUIDKey{}).(string); ok {
        return tenantID
    }
    return nil // No tenant context available
}

// SetTenantUID sets the tenant UID in the context. This should be called during authentication
// to associate the authenticated user's tenant with the request context.
func (ctx *MyAppContext) SetTenantUID(c context.Context, tenantUID interface{}) context.Context {
    // Store the tenant UID in the context under the tenant uid key
    return context.WithValue(c, tenantUIDKey{}, tenantUID)
}
```

### 2. Configure Your GORM Models

Add a tenant UID field to your GORM models:

```go
type User struct {
    ID        uint   `gorm:"primarykey"`
    Name      string
    Email     string
    TenantUID string `gorm:"column:tenant_uid;not null"`
}

type Product struct {
    ID        uint   `gorm:"primarykey"`
    Name      string
    Price     float64
    TenantUID string `gorm:"column:tenant_uid;not null"`
}
```

### 3. Register the Plugin

Initialize and register the plugin with your GORM database:

```go
package main

import (
    "gorm.io/gorm"
    "gorm.io/driver/sqlite"
    enforced_tenant "github.com/mfv-ferri/enforced-tenant"
)

func main() {
    db, err := gorm.Open(sqlite.Open("test.db"), &gorm.Config{})
    if err != nil {
        panic("failed to connect database")
    }

    // Initialize your app context
    appContext := &MyAppContext{}

    // Register the enforced tenant plugin
    plugin := enforced_tenant.NewEnforcedTenantPlugin("tenant_uid", appContext)
    db.Use(plugin)

    // Now all queries will be validated for tenant ownership
}
```

## Usage Examples

### Query Validation

Once the plugin is registered, all queries are automatically validated:

```go
// This will only succeed if the returned user belongs to the current tenant
var user User
result := db.WithContext(ctx).First(&user, 1)
if result.Error != nil {
    // Could be ErrTenantUIDNotMatched if user belongs to different tenant
    log.Printf("Query failed: %v", result.Error)
}

// Works with slices too - all records must belong to current tenant
var users []User
result = db.WithContext(ctx).Find(&users)
if result.Error != nil {
    // Will fail if any user in the slice belongs to different tenant
    log.Printf("Query failed: %v", result.Error)
}
```

### Error Handling

The plugin provides specific error types for different failure scenarios:

```go
import "errors"

result := db.WithContext(ctx).Find(&users)
if result.Error != nil {
    switch {
    case errors.Is(result.Error, enforced_tenant.ErrTenantUIDColumnNotFound):
        log.Println("Model doesn't have the required tenant UID column")
    case errors.Is(result.Error, enforced_tenant.ErrTenantUIDNotMatched):
        log.Println("Query returned records from different tenant")
    default:
        log.Printf("Other database error: %v", result.Error)
    }
}
```

## Configuration

### Custom Tenant Column Name

You can specify a different column name for the tenant UID:

```go
// Use "organization_id" instead of "tenant_uid"
plugin := enforced_tenant.NewEnforcedTenantPlugin("organization_id", appContext)
db.Use(plugin)
```

### Model Configuration

Make sure your models have the tenant UID field with the correct column name:

```go
type Document struct {
    ID             uint   `gorm:"primarykey"`
    Title          string
    Content        string
    OrganizationID string `gorm:"column:organization_id;not null"`
}
```

## How It Works

1. **Registration**: The plugin registers an `afterQuery` callback with GORM
2. **Context Extraction**: After each query, it extracts the tenant UID from the request context
3. **Validation**: It validates that all returned records have the correct tenant UID
4. **Error Handling**: If validation fails, it sets an appropriate error on the database instance

## Error Types

The plugin defines two specific error types:

- `ErrTenantUIDColumnNotFound`: The model doesn't have the specified tenant UID column
- `ErrTenantUIDNotMatched`: Query results contain records from a different tenant

## Behavior Details

### When Tenant Context is Missing

If `AppContext.GetTenantUID()` returns `nil`, the plugin will skip validation. This allows for:
- System-level operations that span multiple tenants
- Administrative queries
- Initialization scripts

### Multi-Record Validation

For slice and array results, the plugin validates every record. If any single record fails validation, the entire query fails with an error.

### Zero Values

The plugin handles zero/empty values in tenant UID fields by treating them as validation failures (unless the context tenant UID is also nil/empty).

## Best Practices

1. **Always Use Context**: Make sure to pass context with tenant information to your queries
2. **Handle Errors**: Always check for and handle tenant validation errors
3. **Test Thoroughly**: Use the provided error types to write comprehensive tests
4. **Database Constraints**: Consider adding database-level constraints for tenant isolation
5. **Index the Tenant Column**: Add database indexes on your tenant UID columns for performance

## Example Integration with HTTP Middleware

```go
func TenantMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Extract tenant from JWT, header, subdomain, etc.
        tenantID := extractTenantFromRequest(r)
        
        // Add to context
        ctx := context.WithValue(r.Context(), "tenant_id", tenantID)
        
        // Continue with tenant context
        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

## Testing

The plugin includes comprehensive tests. Run them with:

```bash
go test -v
```

## Requirements

- Go 1.23.0 or later
- GORM v1.25.12 or later

## License

This project is open source. Please refer to the license file for details.

## Contributing

Contributions are welcome! Please feel free to submit issues, feature requests, or pull requests.
