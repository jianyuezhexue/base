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
go test ./db/

# Run a single test function
go test ./exampleLogic/ -run TestCreate -v
go test ./exampleLogic/ -run TestUpdate -v
go test ./exampleLogic/ -run TestList -v

# Run tests with verbose output
go test ./... -v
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

### BaseModel (base.go)

The core `BaseModel[T any]` struct provides 40+ methods including:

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
- `MakeCondition(data)` - Build GORM query conditions from struct tags
- `Transaction(func(tx *gorm.DB) error)` - Transaction management

### Search DSL (db/search.go)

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

Supported query types: `exact`, `iexact`, `contains`, `icontains`, `gt`, `gte`, `lt`, `lte`, `startswith`, `istartswith`, `endswith`, `iendswith`, `in`, `isnull`, `order`, `left` (join)

### Standard SOP (Standard Operating Procedure)

**Input Direction (Create/Update):**
1. Receive parameters & basic validation
2. Instantiate entity: `NewEntity(ctx)`
3. Fill data: `SetData(data)` or `LoadById(id)` for updates
4. Business validation: `Validate()`
5. Data repair: `Repair()`
6. Query old data if needed: `GetById(id)`
7. Validation involving old data (state checks, etc.)
8. Save: `Create()` or `Update()` (typically within `Transaction()`)
9. Record operation log

**Output Direction (Query/List):**
1. Receive parameters
2. Instantiate entity: `NewEntity(ctx)`
3. Build query conditions: `MakeCondition(searchReq)`
4. Query data: `Count()` and `List()`
5. Complete data for each item: `Complete()`
6. Return data

**Complex Business Logic:**
1. Instantiate multiple entities: `entityA := NewEntityA(ctx)`, `entityB := NewEntityB(ctx)`
2. Set/load data for each entity
3. Call entity capabilities: `entityA.AbilityX()`
4. Use `Transaction()` to coordinate across entities
5. Call more capabilities within transaction

### Entity Implementation Pattern

Each business entity must:

1. **Embed BaseModel:**
```go
type SalesOrderEntity struct {
    base.BaseModel[SalesOrderEntity]
    OrderId      string `json:"orderId"`
    Status       int    `json:"status"`
    // ... business fields
}
```

2. **Define Interface extending BaseModelInterface:**
```go
type SalesOrderInterface interface {
    base.BaseModelInterface[SalesOrderEntity]
    // Add custom business methods here
}
```

3. **Implement Required Hooks:**
```go
func (m *SalesOrderEntity) Validate() error { /* validation logic */ }
func (m *SalesOrderEntity) Repair() error   { /* data repair logic */ }
func (m *SalesOrderEntity) Complete() error { /* data completion logic */ }
```

4. **Provide Constructor:**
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

### Database Configuration

Default MySQL connection (db/db.go):
- Host: `localhost:3306`
- User: `root/root`
- Database: `admin`
- Connection pool: 100 max idle/open connections

The library uses GORM with `SingularTable` naming strategy.

### Security Features

- **SQL Injection Protection**: `validateSafeColumnName()` validates column names against a regex pattern (`^[a-zA-Z_][a-zA-Z0-9_]*(
[a-zA-Z_][a-zA-Z0-9_]*)*$`) before including in SQL queries
- **Audit Fields**: Automatic tracking of CreateBy, CreateByName, CreatedAt, UpdateBy, UpdateByName, UpdatedAt via GORM hooks

### Key Packages

| Package | Purpose |
|---------|---------|
| `base.go` | Core library with BaseModel struct and 40+ methods |
| `db/` | Database utilities: MySQL init, search DSL, custom types (LocalTime, StringArray) |
| `localCache/` | Thread-safe singleton cache with TTL support |
| `tool/` | Deep/shallow copy utilities with custom converters |
| `exampleDomain/` | Example domain models (SalesOrder, SalesOrderDetail) |
| `exampleLogic/` | Test examples demonstrating usage patterns |

## Testing Approach

Tests use `testify/assert` and simulate Gin contexts:

```go
ctx := &gin.Context{Request: &http.Request{}}
ctx.Set("currUserId", "1")
ctx.Set("currUserName", "张三")
```

Reference tests: `exampleLogic/order_test.go` demonstrates:
- `TestCreate` - Create flow with transaction
- `TestUpdate` - Update flow with LoadById
- `TestList` - Query with pagination and preloads
- `TestEventExecution` - State machine workflow

## Dependencies

Key external dependencies (from go.mod):
- `github.com/gin-gonic/gin v1.10.0` - Web framework for context handling
- `gorm.io/gorm v1.26.1` - ORM library
- `gorm.io/driver/mysql v1.5.7` - MySQL driver
- `github.com/looplab/fsm v1.0.3` - Finite State Machine for workflows
- `github.com/jinzhu/copier v0.4.0` - Struct copying
- `github.com/stretchr/testify v1.9.0` - Testing framework
