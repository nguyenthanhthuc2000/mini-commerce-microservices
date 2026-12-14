# Mini Commerce Microservices Demo

> Kế hoạch học tập và triển khai trong 14 ngày  
> Stack: React + TypeScript, Laravel, Go + Gin, MySQL, PostgreSQL, RabbitMQ, Redis, Nginx, Docker Compose.

## 1. Mục tiêu

Xây dựng một hệ thống thương mại điện tử mini theo kiến trúc Microservices để thực hành:

- Phân chia bounded context và trách nhiệm service.
- Database per Service.
- Giao tiếp đồng bộ bằng REST API.
- Giao tiếp bất đồng bộ bằng RabbitMQ.
- SQL transaction, concurrency và chống overselling.
- JWT authentication giữa các service.
- Idempotency, timeout, retry và xử lý lỗi.
- Docker Compose, integration testing và logging.

**Thời lượng:** 14 ngày, dự kiến 3–4 giờ/ngày.

## 2. Phạm vi hệ thống

| Thành phần | Công nghệ | Database | Trách nhiệm |
|---|---|---|---|
| Frontend | React + TypeScript | — | Giao diện người dùng |
| API Gateway | Nginx | — | Routing, reverse proxy |
| Auth Service | Laravel | MySQL `auth_db` | User, authentication |
| Product Service | Laravel | MySQL `product_db` | Product, Category |
| Order Service | Go + Gin | PostgreSQL `order_db` | Order, Order Items |
| Inventory Service | Go + Gin | PostgreSQL `inventory_db` | Stock, Reservation |
| Message Broker | RabbitMQ | — | Event communication |
| Cache | Redis | — | Cache, hỗ trợ idempotency |

MySQL có thể chạy trong một container và chứa hai database logic riêng. PostgreSQL cũng tương tự. Mỗi service chỉ được quyền truy cập database do mình sở hữu.

## 3. Architecture

```mermaid
flowchart TB
    FE[React + TypeScript]
    GW[Nginx API Gateway]

    FE --> GW

    GW --> AUTH[Auth Service - Laravel]
    GW --> PRODUCT[Product Service - Laravel]
    GW --> ORDER[Order Service - Go]
    GW --> INVENTORY[Inventory Service - Go]

    AUTH --> AUTHDB[(MySQL: auth_db)]
    PRODUCT --> PRODUCTDB[(MySQL: product_db)]
    ORDER --> ORDERDB[(PostgreSQL: order_db)]
    INVENTORY --> INVENTORYDB[(PostgreSQL: inventory_db)]

    ORDER <-->|REST: product lookup| PRODUCT
    ORDER <-->|REST: reserve / release| INVENTORY

    ORDER -->|Publish events| MQ[RabbitMQ]
    MQ -->|Consume events| INVENTORY

    AUTH -.-> REDIS[(Redis)]
    ORDER -.-> REDIS
```

### 3.1. Synchronous communication

- React gọi API qua Nginx.
- Order Service gọi Product Service để lấy thông tin và giá sản phẩm.
- Order Service gọi Inventory Service để giữ hoặc hoàn hàng.
- Các request nội bộ phải có timeout và giới hạn retry.

### 3.2. Asynchronous communication

RabbitMQ dùng để phát và nhận event nghiệp vụ. Bắt đầu bằng event `order.created` sau khi order được lưu thành công. Consumer cần manual ACK, retry có giới hạn, DLQ và xử lý duplicate event.

### 3.3. Quy tắc kiến trúc

- Không truy vấn trực tiếp database của service khác.
- Không tạo foreign key xuyên database/service.
- Không tin giá do frontend gửi lên; Order Service lấy giá từ Product Service.
- Lưu snapshot tên và giá sản phẩm trong `order_items`.
- Dùng UUID cho định danh order/reservation.
- Không giả định message chỉ được giao đúng một lần.
- Không dùng một SQL transaction để bao trùm nhiều service.

## 4. Order creation flow

```mermaid
sequenceDiagram
    participant UI as React
    participant GW as Nginx
    participant O as Order Service
    participant P as Product Service
    participant I as Inventory Service
    participant DB as Order PostgreSQL
    participant MQ as RabbitMQ

    UI->>GW: POST /api/orders + JWT + Idempotency-Key
    GW->>O: Forward request
    O->>P: Get product details and prices
    P-->>O: Product data
    O->>I: Reserve stock
    I-->>O: Reservation result

    alt Reservation successful
        O->>DB: Insert order and items (transaction)
        DB-->>O: Commit
        O->>MQ: Publish order.created
        O-->>UI: 201 Created
    else Reservation failed
        O-->>UI: 409 Insufficient stock
    end
```

**Compensation:** Nếu Inventory đã reserve nhưng Order không thể lưu, Order Service phải gọi Inventory Service để release reservation. Đây là Saga orchestration đơn giản. Hai database không có distributed transaction chung.

## 5. Database schema

### 5.1. Auth Service — MySQL `auth_db`

#### `users`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | BIGINT | PK |
| name | VARCHAR(150) | User name |
| email | VARCHAR(255) | UNIQUE |
| password | VARCHAR(255) | Password hash |
| status | VARCHAR(20) | ACTIVE / INACTIVE |
| created_at | TIMESTAMP | Created time |
| updated_at | TIMESTAMP | Updated time |

Token storage tùy lựa chọn triển khai: Laravel Sanctum hoặc giải pháp JWT/OAuth phù hợp. Không cần triển khai đồng thời nhiều cơ chế.

JWT nên có các claim như `sub`, `iss`, `exp`, `iat` và role/scope cần thiết. Nếu Go tự xác minh JWT, dùng public key để verify chữ ký; không tin payload chưa xác minh.

### 5.2. Product Service — MySQL `product_db`

#### `categories`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | BIGINT | PK |
| name | VARCHAR(100) | Category name |
| slug | VARCHAR(120) | UNIQUE |
| created_at | TIMESTAMP | Created time |

#### `products`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | BIGINT | PK |
| category_id | BIGINT | FK trong cùng product_db |
| sku | VARCHAR(50) | UNIQUE |
| name | VARCHAR(255) | Product name |
| description | TEXT | Description |
| price | DECIMAL(15,2) | Giá, không âm |
| status | VARCHAR(20) | ACTIVE / INACTIVE |
| created_at | TIMESTAMP | Created time |
| updated_at | TIMESTAMP | Updated time |

Quy tắc: không xóa cứng sản phẩm đã có thể được tham chiếu bởi order; chuyển status sang `INACTIVE`.

### 5.3. Order Service — PostgreSQL `order_db`

#### `orders`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | UUID | PK |
| order_code | VARCHAR(30) | UNIQUE |
| user_id | BIGINT | Logical reference tới Auth |
| status | VARCHAR(30) | PENDING / CONFIRMED / CANCELLED |
| subtotal | NUMERIC(15,2) | Tổng tiền hàng |
| total_amount | NUMERIC(15,2) | Thành tiền |
| idempotency_key | VARCHAR(100) | UNIQUE, theo phạm vi user |
| created_at | TIMESTAMPTZ | Created time |
| updated_at | TIMESTAMPTZ | Updated time |

Nên dùng unique constraint trên `(user_id, idempotency_key)` thay vì key global nếu idempotency key được định danh theo user.

#### `order_items`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | UUID | PK |
| order_id | UUID | FK tới orders |
| product_id | BIGINT | Logical reference tới Product |
| product_name | VARCHAR(255) | Snapshot tên |
| unit_price | NUMERIC(15,2) | Snapshot giá |
| quantity | INTEGER | Số lượng > 0 |
| subtotal | NUMERIC(15,2) | unit_price × quantity |

#### `order_events` — tùy chọn nâng cao

| Column | Type | Meaning |
|---|---|---|
| id | UUID | PK |
| order_id | UUID | Order reference |
| event_type | VARCHAR(100) | Event name |
| payload | JSONB | Event payload |
| created_at | TIMESTAMPTZ | Created time |

Có thể dùng `order_events` hoặc bảng `outbox_events` khi học Transactional Outbox. Không bắt buộc trong MVP ban đầu.

### 5.4. Inventory Service — PostgreSQL `inventory_db`

#### `stocks`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | UUID | PK |
| product_id | BIGINT | UNIQUE, logical Product reference |
| available_quantity | INTEGER | Số lượng khả dụng |
| reserved_quantity | INTEGER | Số lượng đã giữ |
| updated_at | TIMESTAMPTZ | Updated time |

#### `inventory_reservations`

| Column | Type | Constraint / Meaning |
|---|---|---|
| id | UUID | PK |
| order_id | UUID | Order reference |
| product_id | BIGINT | Product reference |
| quantity | INTEGER | Quantity > 0 |
| status | VARCHAR(20) | RESERVED / RELEASED / COMMITTED |
| expires_at | TIMESTAMPTZ | Reservation expiry |
| created_at | TIMESTAMPTZ | Created time |

Nên tạo unique constraint `(order_id, product_id)` để hỗ trợ idempotency. Thêm index cho `order_id`, `status`, `expires_at`.

### 5.5. Inventory concurrency

Ví dụ giữ 2 sản phẩm:

```sql
UPDATE stocks
SET available_quantity = available_quantity - 2,
    reserved_quantity = reserved_quantity + 2
WHERE product_id = 101
  AND available_quantity >= 2;
```

Kiểm tra số dòng bị ảnh hưởng. Nếu bằng 0, không đủ hàng hoặc sản phẩm không tồn tại.

Với nhiều sản phẩm trong một reservation, phải xử lý toàn bộ trong một transaction: khóa/cập nhật theo thứ tự ổn định, kiểm tra tất cả item, rollback nếu bất kỳ item nào thất bại. Điều này tránh giữ được một phần hàng rồi thất bại ở item khác.

## 6. API contracts

Base URL local: `http://localhost`

### 6.1. Auth Service — Laravel

| Method | Endpoint | Description |
|---|---|---|
| POST | `/api/auth/register` | Register |
| POST | `/api/auth/login` | Login |
| GET | `/api/auth/me` | Current user |
| POST | `/api/auth/logout` | Logout / revoke token |

Login request:

```json
{
  "email": "user@example.com",
  "password": "password123"
}
```

Login response:

```json
{
  "access_token": "<signed-token>",
  "token_type": "Bearer",
  "expires_in": 3600,
  "user": {
    "id": 1001,
    "name": "Demo User",
    "email": "user@example.com"
  }
}
```

### 6.2. Product Service — Laravel

| Method | Endpoint | Description |
|---|---|---|
| GET | `/api/products` | List, search, paginate |
| GET | `/api/products/:id` | Product detail |
| POST | `/api/products` | Create product |
| PUT | `/api/products/:id` | Update product |
| DELETE | `/api/products/:id` | Deactivate product |
| GET | `/api/categories` | List categories |

Create product request:

```json
{
  "category_id": 1,
  "sku": "IPHONE-16-001",
  "name": "iPhone 16",
  "price": 20000000,
  "description": "Demo product"
}
```

### 6.3. Order Service — Go

| Method | Endpoint | Description |
|---|---|---|
| POST | `/api/orders` | Create order |
| GET | `/api/orders` | List current user's orders |
| GET | `/api/orders/:id` | Order detail |
| POST | `/api/orders/:id/cancel` | Cancel order |

Create order request:

```http
POST /api/orders
Authorization: Bearer <JWT>
Idempotency-Key: checkout-abc-001
Content-Type: application/json
```

```json
{
  "items": [
    { "product_id": 101, "quantity": 2 },
    { "product_id": 102, "quantity": 1 }
  ]
}
```

Response:

```json
{
  "data": {
    "id": "019a1234-5678-7000-8000-123456789abc",
    "order_code": "ORD-20261214-001",
    "status": "CONFIRMED",
    "total_amount": 45000000,
    "items": [
      {
        "product_id": 101,
        "product_name": "iPhone 16",
        "quantity": 2,
        "unit_price": 20000000,
        "subtotal": 40000000
      }
    ]
  }
}
```

Lỗi thiếu hàng:

```json
{
  "error": {
    "code": "INSUFFICIENT_STOCK",
    "message": "Product 101 is out of stock"
  }
}
```

### 6.4. Inventory Service — Go

Các endpoint này là internal API, không expose trực tiếp cho public client.

| Method | Endpoint | Description |
|---|---|---|
| GET | `/internal/stocks/:productId` | Get stock |
| POST | `/internal/reservations` | Reserve stock |
| POST | `/internal/reservations/:id/release` | Release reservation |
| POST | `/internal/reservations/:id/commit` | Commit reservation |

Reservation request:

```json
{
  "order_id": "019a1234-5678-7000-8000-123456789abc",
  "items": [
    { "product_id": 101, "quantity": 2 }
  ]
}
```

Reservation response:

```json
{
  "data": {
    "reservation_id": "019a1234-5678-7000-8000-987654321abc",
    "status": "RESERVED",
    "items": [
      { "product_id": 101, "reserved_quantity": 2 }
    ]
  }
}
```

### 6.5. HTTP status conventions

| Status | Meaning |
|---|---|
| 200 | Success |
| 201 | Created |
| 400 | Invalid request |
| 401 | Unauthenticated |
| 403 | Forbidden |
| 404 | Not found |
| 409 | Conflict / insufficient stock |
| 500 | Internal server error |
| 503 | Service unavailable |

### 6.6. RabbitMQ event contracts

Exchange: `commerce.events` (topic exchange).

Routing keys:

- `order.created`
- `inventory.reserved`
- `inventory.reservation_failed`

Event `order.created`:

```json
{
  "event_id": "uuid",
  "event_type": "order.created",
  "version": 1,
  "occurred_at": "2026-12-14T10:00:00Z",
  "data": {
    "order_id": "uuid",
    "user_id": 1001,
    "total_amount": 45000000
  }
}
```

Event `inventory.reserved`:

```json
{
  "event_id": "uuid",
  "event_type": "inventory.reserved",
  "version": 1,
  "occurred_at": "2026-12-14T10:00:01Z",
  "data": {
    "order_id": "uuid",
    "reservation_id": "uuid"
  }
}
```

Event `inventory.reservation_failed`:

```json
{
  "event_id": "uuid",
  "event_type": "inventory.reservation_failed",
  "version": 1,
  "data": {
    "order_id": "uuid",
    "reason": "INSUFFICIENT_STOCK"
  }
}
```

Consumer requirements:

- Manual ACK.
- Idempotent processing.
- Retry giới hạn.
- Dead Letter Queue.
- Có thể nhận duplicate event.
- Có version trong event contract.
- Dùng Transactional Outbox khi cần đảm bảo database commit và publish event không bị lệch nhau.

## 7. Frontend scope

React + TypeScript, Vite.

| Screen | Features |
|---|---|
| Login / Register | Authentication |
| Product listing | Search, pagination |
| Product detail | Product information |
| Cart | Add, remove, update quantity |
| Checkout | Create order |
| Order history | List user's orders |
| Order detail | Status and items |

Thư viện:

- Zustand: cart và client state.
- TanStack Query: API/server state.
- Axios: HTTP client.
- MUI hoặc Tailwind CSS: UI.

Không lưu mật khẩu hoặc thông tin nhạy cảm trong local storage. Chọn cách lưu token phù hợp với threat model của demo; ưu tiên cookie `HttpOnly`, `Secure`, `SameSite` nếu triển khai web authentication thực tế.

## 8. Repository structure

```text
microservices-demo/
├── frontend/
│   └── web-app/
│       ├── src/
│       │   ├── features/
│       │   │   ├── auth/
│       │   │   ├── products/
│       │   │   ├── cart/
│       │   │   └── orders/
│       │   ├── components/
│       │   ├── services/
│       │   ├── stores/
│       │   └── lib/
│       └── Dockerfile
│
├── services/
│   ├── auth-service/
│   ├── product-service/
│   ├── order-service/
│   │   ├── cmd/api/
│   │   ├── internal/
│   │   │   ├── handler/
│   │   │   ├── service/
│   │   │   ├── repository/
│   │   │   ├── model/
│   │   │   ├── middleware/
│   │   │   └── config/
│   │   ├── migrations/
│   │   ├── tests/
│   │   └── go.mod
│   └── inventory-service/
│       ├── cmd/api/
│       ├── internal/
│       ├── migrations/
│       └── go.mod
│
├── infrastructure/
│   ├── nginx/
│   ├── mysql/
│   ├── postgres/
│   ├── rabbitmq/
│   └── redis/
│
├── docs/
│   ├── architecture.md
│   ├── api-contracts/
│   ├── database-design.md
│   └── event-contracts.md
│
├── docker-compose.yml
├── .env.example
└── README.md
```

Go services có thể dùng chung quy ước cấu trúc, nhưng không chia sẻ business logic xuyên service.

## 9. Technology stack

| Layer | Technology |
|---|---|
| Frontend | React, TypeScript, Vite |
| UI | MUI hoặc Tailwind CSS |
| Client State | Zustand |
| Server State | TanStack Query |
| HTTP Client | Axios |
| PHP Backend | Laravel |
| Go Backend | Go + Gin |
| Go PostgreSQL | pgx + SQL |
| PHP Database | MySQL 8 |
| Go Database | PostgreSQL 16 |
| Cache | Redis |
| Message Broker | RabbitMQ |
| Gateway | Nginx |
| Container | Docker Compose |
| API Docs | Swagger / OpenAPI |
| PHP Tests | PHPUnit |
| Go Tests | go test |
| Frontend Tests | Vitest |

**Khuyến nghị:** Dùng pgx và SQL thuần cho Go để học transaction, row locking, constraint và concurrency. Không cần đưa GORM vào project này.

## 10. 14-day roadmap

### Sprint 1 — Foundation & Core Services (Day 1–7)

Mục tiêu: Có thể đăng nhập, xem sản phẩm và tạo đơn hàng qua API.

#### Day 1 — System Design & Infrastructure

- [ ] Viết architecture overview.
- [ ] Xác định trách nhiệm 4 services.
- [ ] Thiết kế database schema.
- [ ] Tạo Git repository.
- [ ] Viết Docker Compose.
- [ ] Setup MySQL, PostgreSQL, Redis, RabbitMQ.
- [ ] Setup Nginx Gateway.

**Deliverable:** Infrastructure khởi chạy bằng `docker compose up`.

#### Day 2 — Laravel Auth Service

- [ ] Setup Laravel.
- [ ] Migration users.
- [ ] Register / Login.
- [ ] Password hashing.
- [ ] JWT authentication.
- [ ] Auth middleware.
- [ ] API documentation.
- [ ] Unit tests.

**Deliverable:** Đăng nhập và nhận access token.

#### Day 3 — Laravel Product Service

- [ ] Setup Laravel + MySQL riêng.
- [ ] Category migration.
- [ ] Product migration.
- [ ] CRUD Product.
- [ ] Pagination / Search.
- [ ] Validation.
- [ ] API Resource.
- [ ] Seed dữ liệu demo.

**Deliverable:** Product API hoạt động đầy đủ.

#### Day 4 — Go Order Service Foundation

- [ ] Setup Go module.
- [ ] Setup Gin.
- [ ] PostgreSQL connection.
- [ ] Migration orders và order_items.
- [ ] Health check.
- [ ] Repository layer.
- [ ] Service layer.
- [ ] Handler layer.
- [ ] JWT middleware.
- [ ] Graceful shutdown.

**Deliverable:** Go service chạy độc lập và kết nối PostgreSQL.

#### Day 5 — Go Inventory Service

- [ ] Setup Go + Gin.
- [ ] Migration stocks.
- [ ] Migration inventory_reservations.
- [ ] API kiểm tra tồn kho.
- [ ] API reserve stock.
- [ ] API release stock.
- [ ] SQL transaction.
- [ ] Test request đồng thời.

**Deliverable:** Inventory không cho phép overselling.

#### Day 6 — Service Integration

- [ ] Order gọi Product Service.
- [ ] Order gọi Inventory Service.
- [ ] Xử lý timeout.
- [ ] Xử lý lỗi service unavailable.
- [ ] Tạo Order.
- [ ] Tích hợp reservation.
- [ ] Compensation khi lưu order thất bại.
- [ ] Test toàn bộ flow bằng Postman.

**Deliverable:** Tạo được order qua nhiều service.

#### Day 7 — Review & Testing

- [ ] Review database.
- [ ] Kiểm tra transaction.
- [ ] Kiểm tra JWT.
- [ ] Test thiếu hàng.
- [ ] Test Product Service lỗi.
- [ ] Test Inventory Service lỗi.
- [ ] Fix bug và cập nhật tài liệu.

**Deliverable:** Backend MVP hoạt động ổn định.

### Sprint 2 — Frontend, Messaging & Reliability (Day 8–14)

Mục tiêu: Có UI, event-driven communication và kiểm thử hệ thống.

#### Day 8 — React Foundation

- [ ] Setup React + TypeScript + Vite.
- [ ] Setup UI framework.
- [ ] Setup Axios.
- [ ] Setup TanStack Query.
- [ ] Setup Zustand.
- [ ] Login page.
- [ ] Authentication state.
- [ ] Protected routes.

**Deliverable:** React đăng nhập thành công.

#### Day 9 — Product & Cart UI

- [ ] Product listing.
- [ ] Product detail.
- [ ] Search và pagination.
- [ ] Add to cart.
- [ ] Update quantity.
- [ ] Cart summary.

**Deliverable:** Hoàn thành trải nghiệm mua hàng cơ bản.

#### Day 10 — Checkout & Order UI

- [ ] Checkout.
- [ ] Call Order Service.
- [ ] Order success screen.
- [ ] Order history.
- [ ] Order detail.
- [ ] Error handling.
- [ ] Loading state.

**Deliverable:** Có thể mua hàng qua giao diện.

#### Day 11 — RabbitMQ

- [ ] Setup exchange.
- [ ] Setup queues.
- [ ] Implement publisher.
- [ ] Implement consumer.
- [ ] Publish OrderCreated.
- [ ] Consume event.
- [ ] Manual ACK.
- [ ] Retry và DLQ.

**Deliverable:** Có ít nhất một luồng event-driven hoạt động.

#### Day 12 — Go Advanced

- [ ] Implement concurrency-safe stock reservation.
- [ ] Test race condition.
- [ ] Context cancellation.
- [ ] Timeout.
- [ ] Idempotency.
- [ ] Retry strategy.
- [ ] Graceful shutdown.

**Deliverable:** Go service xử lý lỗi và request đồng thời an toàn.

#### Day 13 — Integration & Observability

- [ ] Integration tests.
- [ ] Test toàn bộ flow.
- [ ] Structured logging.
- [ ] Correlation ID.
- [ ] Kiểm tra RabbitMQ queue.
- [ ] Kiểm tra database consistency.
- [ ] Viết README.
- [ ] Architecture diagram.

**Deliverable:** Hệ thống có thể debug và kiểm thử.

#### Day 14 — Final Demo

- [ ] Build Docker images.
- [ ] Chạy toàn bộ hệ thống.
- [ ] Test đăng nhập.
- [ ] Test mua hàng.
- [ ] Test thiếu hàng.
- [ ] Test service downtime.
- [ ] Test concurrency.
- [ ] Hoàn thiện tài liệu và demo video.

**Deliverable:** Project hoàn chỉnh có thể trình bày.

## 11. Learning roadmap

| Day | Chủ đề cần hiểu |
|---|---|
| 1 | Monolith vs Microservices, DDD, Bounded Context |
| 2 | Authentication, JWT, OAuth2 |
| 3 | RESTful API, API Contract |
| 4 | Go project structure, DI, Interface |
| 5 | SQL Transaction, Row Locking |
| 6 | Service-to-Service Communication |
| 7 | Failure Handling, Compensation |
| 8 | React Architecture, Server State |
| 9 | State Management |
| 10 | API Integration |
| 11 | RabbitMQ, Pub/Sub, Event-driven |
| 12 | Goroutines, Race Condition, Context |
| 13 | Observability, Integration Testing |
| 14 | System Design, Deployment |

## 12. Go practical exercises

| Exercise | Concepts |
|---|---|
| Xử lý 100 request reserve đồng thời | Goroutines, concurrency |
| 10 người mua khi còn 5 sản phẩm | Race condition, SQL locking |
| Service gọi API mất 5 giây | Context, timeout |
| Client gửi cùng request 2 lần | Idempotency |
| RabbitMQ gửi trùng event | Consumer idempotency |
| Database mất kết nối | Error handling |
| Shutdown khi đang xử lý request | Graceful shutdown |

### Concurrency scenario

- Product A có tồn kho 10.
- 100 người cùng đặt 1 sản phẩm.
- Mỗi người đặt 1 sản phẩm.
- Tối đa 10 reservation thành công.
- Không có thời điểm nào `available_quantity` âm.
- Tổng số lượng đã reserve phải nhất quán với reservation records.

Kiểm chứng bằng SQL và integration test, không chỉ dựa trên HTTP response.

## 13. Definition of Done

- [ ] Docker Compose khởi động toàn bộ hệ thống.
- [ ] Đăng ký và đăng nhập bằng Laravel.
- [ ] Go xác thực JWT.
- [ ] React hiển thị sản phẩm từ Laravel.
- [ ] Go tạo order và lưu PostgreSQL.
- [ ] Go gọi Inventory Service để reserve stock.
- [ ] Các service không truy cập trực tiếp database của nhau.
- [ ] Không overselling khi có 100 request đồng thời.
- [ ] Idempotency-Key không tạo order trùng.
- [ ] RabbitMQ nhận và consumer xử lý `OrderCreated`.
- [ ] Service lỗi trả response phù hợp, không treo vô hạn.
- [ ] Có unit test, integration test và README.

## 14. Day 1 — Getting Started

### Tạo repository

```bash
mkdir microservices-demo
cd microservices-demo

git init

mkdir -p frontend/web-app

mkdir -p services/{auth-service,product-service}
mkdir -p services/{order-service,inventory-service}

mkdir -p infrastructure/{nginx,mysql,postgres,rabbitmq}

mkdir -p docs/{api-contracts,database}
```

### Local ports

| Service | Port |
|---|---:|
| React | 5173 |
| Nginx | 80 |
| Auth Laravel | 8001 |
| Product Laravel | 8002 |
| Order Go | 8003 |
| Inventory Go | 8004 |
| MySQL | 3306 |
| PostgreSQL | 5432 |
| RabbitMQ Management | 15672 |
| Redis | 6379 |

Trong Docker network, backend gọi nhau bằng service name và internal port, không dùng `localhost` của container khác.

### Day 1 execution order

1. Tạo GitHub repository `microservices-demo`.
2. Tạo `docker-compose.yml`.
3. Khởi chạy MySQL, PostgreSQL, RabbitMQ, Redis.
4. Setup Nginx Gateway.
5. Viết architecture diagram.
6. Viết database design.
7. Kiểm tra kết nối từ các container.

## 15. Phạm vi ưu tiên

### Must Have

- Database per Service.
- REST API communication.
- JWT Authentication.
- SQL transaction.
- Go concurrency.
- RabbitMQ Publisher / Consumer.
- Docker Compose.
- Integration Testing.

### Should Have

- Saga Pattern hoàn chỉnh.
- Transactional Outbox.
- Redis distributed locking.
- Circuit Breaker.
- Prometheus / Grafana.
- OpenTelemetry.

**Scope guard:** Trong 14 ngày, giữ reserve stock bằng REST đồng bộ để nghiệp vụ dễ kiểm soát. RabbitMQ dùng để phát `order.created` sau khi order được lưu thành công, phục vụ consumer độc lập. Chỉ nâng cấp sang Saga bất đồng bộ khi flow cơ bản đã ổn định.

## 16. Ba vấn đề cần giải quyết tốt

1. **Data Consistency:** Điều gì xảy ra khi Order đã tạo nhưng Inventory không giữ được hàng?
2. **Concurrency:** Điều gì xảy ra khi 100 người cùng mua sản phẩm cuối cùng?
3. **Service Failure:** Điều gì xảy ra khi Product Service hoặc RabbitMQ ngừng hoạt động?

Giải quyết tốt ba vấn đề này quan trọng hơn việc tạo thêm nhiều API CRUD.
