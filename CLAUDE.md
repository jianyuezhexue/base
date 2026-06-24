# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a Go library (`github.com/jianyuezhexue/base`) that provides base model encapsulation for business domain entities. It implements a **rich domain model (充血模型)** architecture pattern that promotes object-oriented development in Go web applications.

- **Language**: Go 1.18+ (uses generics)
- **Framework**: GORM for database, Gin for web context, FSM for state machines
- **Purpose**: Provide foundational CRUD capabilities, validation, state management, and audit tracking to business models through composition

## Common Commands

### Testing
```bash
# Run all tests
go test ./...

# Run tests in a specific package
go test ./exampleLogic/

# Run a single test function with verbose output
go test ./exampleLogic/ -run TestCreate -v
go test ./exampleLogic/ -run TestUpdate -v
go test ./exampleLogic/ -run TestList -v
go test ./exampleLogic/ -run TestEventExecution -v

# Run tests with coverage
go test ./... -cover
```

### Development
```bash
# Download dependencies
go mod download

# Tidy dependencies
go mod tidy

# Build (library only, no main package)
go build ./...
```

## Architecture Overview

### Core Design: Rich Domain Model (充血模型)

The library follows **Domain-Driven Design (DDD)** principles:

1. **Domain Layer**: Each domain has multiple business models (entities)
2. **Entity Layer**: Each entity has capabilities (base capabilities + business capabilities)
3. **Logic Layer**: Instantiates multiple entities and orchestrates their capabilities to implement business logic

### Key Components

| Package | Purpose |
|---------|---------|
| `base.go` | Core library with BaseModel struct and 40+ methods |
| `db/db.go` | MySQL database initialization (localhost:3306, root/root, admin database) |
| `db/search.go` | Tag-based query DSL for building GORM conditions |
| `db/types.go` | Custom types: LocalTime, StringArray |
| `localCache/cache.go` | Thread-safe singleton cache with TTL support |
| `tool/copy.go` | Deep/shallow copy utilities with type converters |
| `exampleDomain/` | Example domain models (SalesOrder, SalesOrderDetail) |
| `exampleLogic/` | Test examples demonstrating usage patterns |

### BaseModel Core Methods

**Data Operations:**
- `Create()`, `CreateWithData(*T)` - Insert new records
- `Update()`, `UpdateWithData(*T)` - Update existing records
- `Del(ids ...uint64)` - Soft delete records
- `LoadById(id)`, `LoadByBusinessCode(field, value)` - Load data into current entity
- `GetById(id)`, `GetByIds(ids)`, `ListByIds(ids)` - Query without modifying entity

**Query Operations:**
- `List(conds...)`, `Count(conds...)` - List and count with search conditions
- `ListByBusinessCode(field, value)`, `ListByBusinessCodes(field, values[])` - Query by business codes
- `MaxId()` - Get maximum ID

**Validation & Data Processing:**
- `Validate()` - Data validation hook (override in entity)
- `Repair()` - Data repair hook (override in entity)
- `Complete()` - Data completion hook (override in entity)
- `CheckBusinessCodeExist()`, `CheckUniqueKeysExist()` - Uniqueness checks
- `CheckBusinessCodesExist()`, `CheckUniqueKeysExistBatch()` - Batch checks

**State Machine:**
- `InitStateMachine(status, events, callback)` - Initialize FSM for workflow states
- `EventExecution(status, event, eventName)` - Execute state transitions

**Utilities:**
- `SetData(data)` - Copy data into entity using deep copy
- `MakeConditon(data)` - Build GORM query conditions from struct tags
- `Transaction(func(tx *gorm.DB) error)` - Transaction management
- `Tx()` - Get current transaction DB (or regular DB if not in transaction)
- `IsInTransaction()` - Check if currently in a transaction

### Entity Lifecycle & Caching

When `NewBaseModel()` is called:
1. Entity pointer is stored in localCache with TTL (context deadline or 5 minutes default)
2. `GetCurrEntity()` retrieves entity from cache by pointer address
3. This enables entity methods to access the concrete type through generics

### GORM Hooks (Automatic)

BaseModel implements GORM hooks for automatic audit field population:
- `BeforeCreate` - Sets CreateBy, CreateByName from context
- `BeforeUpdate` - Sets UpdateBy, UpdateByName from context
- `BeforeSave` - Handles both create and update scenarios
- `BeforeDelete` - Captures operator info before deletion

**Required Context Values:**
```go
ctx.Set("currUserId", "user-id")
ctx.Set("currUserName", "user-name")
```

## Standard SOP (Standard Operating Procedure)

### Input Direction (Create/Update)

```
1. Receive parameters → basic validation
2. Instantiate entity: NewEntity(ctx)
3. Fill data: SetData(data) or LoadById(id) for updates
4. Business validation: Validate()
5. Data repair: Repair()
6. Query old data if needed: GetById(id)
7. Validation involving old data (state checks, etc.)
8. Save: Create() or Update() (typically within Transaction())
9. Record operation log
```

### Output Direction (Query/List)

```
1. Receive parameters
2. Instantiate entity: NewEntity(ctx)
3. Build query conditions: MakeConditon(searchReq)
4. Query data: Count() and List()
5. Complete data for each item: Complete()
6. Return data
```

### Complex Business Logic

```
1. Instantiate multiple entities
2. Set/load data for each entity
3. Call entity capabilities
4. Use Transaction() to coordinate across entities
5. Call more capabilities within transaction
```

## Entity Implementation Pattern

Each business entity must:

### 1. Embed BaseModel

```go
type SalesOrderEntity struct {
    base.BaseModel[SalesOrderEntity]
    OrderId      string `json:"orderId"`
    Status       int    `json:"status"`
    // ... business fields
}
```

### 2. Define Interface extending BaseModelInterface

```go
type SalesOrderInterface interface {
    base.BaseModelInterface[SalesOrderEntity]
    // Add custom business methods here
}
```

### 3. Implement Required Hooks

```go
func (m *SalesOrderEntity) Validate() error { /* validation logic */ }
func (m *SalesOrderEntity) Repair() error   { /* data repair logic */ }
func (m *SalesOrderEntity) Complete() error  { /* data completion logic */ }
```

### 4. Provide Constructor

```go
func NewSalesOrderEntity(ctx *gin.Context, opt ...base.Option[SalesOrderEntity]) SalesOrderInterface {
    entity := &SalesOrderEntity{}
    entity.BaseModel = base.NewBaseModel(ctx, db.InitDb(), entity.TableName(), entity)
    // Apply custom options if provided
    for _, fc := range opt {
        fc(&entity.BaseModel)
    }
    return entity
}
```

## Option Pattern for Configuration

BaseModel supports functional options pattern for customization:

```go
// Preload related entities
preloads := map[string][]any{"SalesOrderDetails": {}}
withPreloads := base.WithPreloads[SalesOrderEntity](preloads)

// Add permission conditions
permissionConds := []base.SearchCondition{
    func(db *gorm.DB) *gorm.DB { return db.Where("tenant_id = ?", tenantId) },
}
withPermissions := base.WithPermissionConditons[SalesOrderEntity](permissionConds...)

// Custom ordering
withOrder := base.WithCustomerOrder[SalesOrderEntity]("created_at desc")

// Apply options
entity := NewSalesOrderEntity(ctx, withPreloads, withPermissions, withOrder)
```

## Search DSL (db/search.go)

Tag-based query building using `search` struct tags:

```go
type SearchRequest struct {
    Name     string `search:"type:icontains;column:name;table:users"`
    Status   []int  `search:"type:in;column:status;table:users"`
    AgeGte   int    `search:"type:gte;column:age;table:users"`
    Page     int    `search:"type:page"`
    PageSize int    `search:"type:pageSize"`
}
```

**Supported query types:**
- `exact`, `iexact` - Exact match (case sensitive/insensitive)
- `contains`, `icontains` - LIKE with wildcards
- `gt`, `gte` - Greater than / greater than or equal
- `lt`, `lte` - Less than / less than or equal
- `startswith`, `istartswith` - Prefix match
- `endswith`, `iendswith` - Suffix match
- `in` - IN query (requires slice)
- `isnull` - NULL check (value "0"/"false" = IS NULL, else IS NOT NULL)
- `order` - ORDER BY (value "asc" or "desc")
- `left` - LEFT JOIN (nested struct for join conditions)
- `page`, `pageSize` - Pagination (page=-1 or pageSize=-1 returns all)

**Important:** Use `MakeConditon` (not `MakeCondition`) - note the spelling.

## Security Features

- **SQL Injection Protection**: `validateSafeColumnName()` validates column names against regex `^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)*$`
- **Audit Fields**: Automatic tracking via GORM hooks: CreateBy, CreateByName, CreatedAt, UpdateBy, UpdateByName, UpdatedAt

## Transaction Management

```go
// Single entity transaction
err := entity.Transaction(func(tx *gorm.DB) error {
    _, err := entity.Create()
    return err
})

// Multiple entities in one transaction
err := order.Transaction(func(tx *gorm.DB) error {
    _, err := order.Create()
    if err != nil {
        return err
    }
    _, err = detail.Create()
    return err
})

// Check if in transaction
if entity.IsInTransaction() {
    // Already in transaction
}
```

**Important:** The library prevents nested transactions. Calling `Transaction()` inside another `Transaction()` will return an error.

## State Machine (FSM)

```go
// Define state transitions
var Events = []fsm.EventDesc{
    {Src: []string{"0"}, Name: "confirm", Dst: "1"},     // draft → confirmed
    {Src: []string{"1"}, Name: "ship", Dst: "2"},        // confirmed → shipped
}

// Initialize state machine with current status
err := entity.InitStateMachine(strconv.Itoa(entity.Status), Events, entity.EventCallBack)

// Execute state transition within transaction
err := entity.Transaction(func(tx *gorm.DB) error {
    return entity.EventExecution(strconv.Itoa(entity.Status), "confirm", "确认订单")
})
```

## Data Copy Utilities (tool/copy.go)

The library provides deep and shallow copy utilities with custom type converters:

```go
// Deep copy (creates new instances for nested objects)
err := tool.CopyDeep(target, source)

// Shallow copy
err := tool.Copy(target, source)
```

**Supported type conversions:**
- `[]string` ↔ `string` (comma-separated)
- `string` ↔ `db.LocalTime`
- `string` ↔ `db.StringArray`
- `string` ↔ `int`
- `string` ↔ `sql.NullTime`

## Testing Approach

Tests use `testify/assert` and simulate Gin contexts:

```go
func TestCreate(t *testing.T) {
    // Setup context
    ctx := &gin.Context{Request: &http.Request{}}
    ctx.Set("currUserId", "1")
    ctx.Set("currUserName", "张三")

    // Create entity
    entity := salesOrder.NewSalesOrderEntity(ctx)

    // Set data and validate
    entity.SetData(reqData)
    entity.Validate()
    entity.Repair()

    // Execute within transaction
    err := entity.Transaction(func(tx *gorm.DB) error {
        _, err := entity.Create()
        return err
    })
    assert.Nil(t, err)
}
```

Reference tests in `exampleLogic/order_test.go` for patterns:
- `TestCreate` - Create flow with transaction
- `TestUpdate` - Update flow with LoadById
- `TestList` - Query with pagination and preloads
- `TestCheckUniqueKeysExistBatch` - Batch uniqueness check
- `TestEventExecution` - State machine workflow

## Dependencies

Key external dependencies (from go.mod):
- `github.com/gin-gonic/gin v1.10.0` - Web framework for context handling
- `gorm.io/gorm v1.26.1` - ORM library
- `gorm.io/driver/mysql v1.5.7` - MySQL driver
- `github.com/looplab/fsm v1.0.3` - Finite State Machine for workflows
- `github.com/jinzhu/copier v0.4.0` - Struct copying
- `github.com/stretchr/testify v1.9.0` - Testing framework