# fiapx-utils

Shared Go utility library for the **FIAP X** video-processing ecosystem. Provides reusable packages for AWS configuration, event-driven messaging (SNS/SQS), observability (Datadog), Fiber HTTP helpers, domain value objects, and error handling — designed to be imported by the services (`fiapx-auth`, `fiapx-api`, `fiapx-processor`).

This module has **no binary**; it is a library only. Namespace `github.com/soat13/*`, Go 1.25.1.

```
go get github.com/soat13/fiapx-utils
```

---

## Packages

### `pkg/awscfg`

Centralized AWS SDK v2 configuration. Supports static credentials and custom endpoints (useful for local development with LocalStack).

```go
import "github.com/soat13/fiapx-utils/pkg/awscfg"

cfg, err := awscfg.New(ctx, awscfg.Config{
    Region:      "us-east-1",
    EndpointURL: "http://localhost:4566", // optional, for local testing
    // AccessKeyID / SecretAccessKey / SessionToken optional (static creds)
})
```

If `AccessKeyID`/`SecretAccessKey` are empty, the SDK's default credential chain is used. `EndpointURL` is applied per-client by the consuming package (SNS/SQS).

---

### `pkg/messaging`

Pub/Sub abstraction layer for event-driven communication between services. SNS/SQS live behind these ports so they can be swapped for another broker (e.g. RabbitMQ) via a single new adapter.

#### Core interfaces

| Interface        | Methods                              | Purpose                       |
| ---------------- | ------------------------------------ | ----------------------------- |
| `Consumer`       | `Subscribe`, `Listen`, `Stop`        | Consume messages from queues  |
| `QueueSender`    | `Send`                               | Send messages to queues       |
| `TopicPublisher` | `Publish`                            | Publish messages to topics    |
| `QueueBroker`    | combines `Consumer` + `QueueSender`  | Full queue broker             |

Message types (`QueueMessage`, `TopicMessage`) carry `EventName`, an arbitrary `Payload`, and an optional `GroupID` (FIFO). `Handler` is `func(ctx, Message) error`.

#### Generic helper

```go
// Decode a message payload into any type
event, err := messaging.DecodePayload[MyEvent](msg)
```

#### `pkg/messaging/sqs` — SQS Broker

Implements `QueueBroker` using AWS SQS. Handles automatic **SNS envelope unwrapping** (extracts `Message` from an SNS `Notification`), FIFO queue-name normalization, Datadog trace-context propagation via the `_datadog` message attribute, and goroutine-based consumers with graceful shutdown.

```go
broker, err := sqs.NewBroker(ctx, awsCfg, "https://sqs.us-east-1.amazonaws.com/123456789")

// Subscribe a handler to a queue (topic -> normalized queue name)
broker.Subscribe("video.status", func(ctx context.Context, msg messaging.Message) error {
    return nil
})

broker.Listen(ctx) // starts one polling goroutine per consumer (non-blocking)
defer broker.Stop() // cancels context, waits for goroutines to drain
```

Queue-name normalization: lowercased, `.` → `-`, `.fifo` suffix preserved (`video.status` → `video-status`).

A **sync broker** runs handlers in-process without AWS — useful for tests:

```go
broker := sqs.NewSyncBroker() // Send() invokes matching subscribers directly; Listen() is a no-op
```

#### `pkg/messaging/sns` — SNS Publisher

Implements `TopicPublisher` using AWS SNS. Topic ARN is built as `baseARN:eventName`.

```go
pub, err := sns.NewPublisher(ctx, awsCfg, "arn:aws:sns:us-east-1:123456789")

err = pub.Publish(ctx, messaging.TopicMessage{
    EventName: "video-status",
    Payload:   myEvent,
    GroupID:   aws.String("video-123"), // optional, FIFO
})
```

---

### `pkg/telemetry`

Full observability stack powered by **Datadog** — structured logging (zerolog), APM tracing, StatsD metrics, health checks, and Fiber middleware. A single `Setup` call wires everything together, configured from environment variables.

```go
import "github.com/soat13/fiapx-utils/pkg/telemetry"

components := telemetry.Setup(app, dbPinger) // app is *fiber.App, dbPinger implements DBPinger
defer telemetry.Shutdown(components)
```

If `app` is `nil`, middleware and health routes are skipped (useful for workers/CLI tools that still need logging and tracing).

#### What `Setup` registers

- **Logger** — zerolog with Datadog trace-ID correlation. JSON output in non-dev environments, console output locally. `LoggerWithTraceContext(ctx)` injects `dd.trace_id`/`dd.span_id`.
- **Tracer** — Datadog APM with runtime metrics (skipped when `DD_TRACE_ENABLED=false`).
- **Metrics** — StatsD client; `RecordHTTPRequest(method, route, status, duration)` emits `http.request.duration` + `http.request.count`.
- **Middleware** (when `app` is provided):
  - `RequestIDMiddleware` — generates/propagates `X-Request-ID`
  - Datadog Fiber trace middleware
  - `RequestLoggingMiddleware` — structured request/response logging (skips `/health*`)
  - `MetricsMiddleware` — automatic HTTP metrics collection
- **Health routes** (when `app` is provided): `/health`, `/health/ready`, `/health/live`, `/health/startup`.

#### Configuration (env)

| Var                 | Default       | Purpose                       |
| ------------------- | ------------- | ----------------------------- |
| `DD_SERVICE`        | *(empty)*     | Service name / metrics namespace |
| `DD_ENV`            | `development` | Environment tag               |
| `DD_VERSION`        | `1.0.0`       | Version tag                   |
| `DD_AGENT_HOST`     | `localhost`   | Datadog agent host            |
| `DD_DOGSTATSD_PORT` | `8125`        | StatsD port                   |
| `DD_TRACE_ENABLED`  | `true`        | Toggle APM tracing            |
| `LOG_LEVEL`         | `info`        | zerolog level                 |

---

### `pkg/dynamo`

DynamoDB health-check adapter implementing `telemetry.DBPinger`. `PingContext` calls `DescribeTable` on the configured table.

```go
import "github.com/soat13/fiapx-utils/pkg/dynamo"

pinger := dynamo.NewPinger(dynamodbClient, "fiapx-auth-users")
components := telemetry.Setup(app, pinger)
```

---

### `pkg/fiberx`

Utilities for the [Fiber](https://gofiber.io/) web framework.

#### Error Handler

Global error handler that maps application errors (via `pkg/error`) to HTTP responses. Integrates with `go-playground/validator` for structured validation error responses (422).

```go
import "github.com/soat13/fiapx-utils/pkg/fiberx"

errorHandler := fiberx.NewErrorHandler(*errorResolver, validate)
app := fiber.New(fiber.Config{ErrorHandler: errorHandler.Handle})
```

Validation failures return `{"code":"INVALID_BODY","message":...,"errors":[{"field","message"}]}`; unmapped errors return a generic `500 INTERNAL_ERROR`.

#### ID Parameter

```go
id, err := fiberx.GetUuidParam(c, "id") // parses UUID route param, returns ErrInvalidID on failure
```

#### Pagination

```go
p := fiberx.NewPagination(c, 50, 0) // extracts limit/offset from query string -> *paging.Paging
```

---

### `pkg/error`

Error registry that maps domain errors to HTTP status codes.

```go
import errorHelper "github.com/soat13/fiapx-utils/pkg/error"

resolver := errorHelper.NewErrorResolver()
resolver.RegisterHTTPNotFoundError(ErrUserNotFound)
resolver.RegisterHTTPConflictError(ErrDuplicateUser)
resolver.RegisterHTTPUnauthorizedError(ErrInvalidCredentials)
resolver.RegisterHTTPBadRequestError(ErrBadInput)
resolver.RegisterHTTPUnprocessableError(ErrUnprocessable)

info, found := resolver.Resolve(err) // info.PrivateCode = HTTP status, info.PublicCode = err.Error()
```

Consumed by `fiberx.ErrorHandler` to translate errors into responses.

---

### `pkg/vo` — Value Objects

Domain-driven value objects with built-in validation. Each constructs with `New(value)`, returning the value object or a validation error.

| Value Object | Package         | Constructor                     | Rules                                                    |
| ------------ | --------------- | ------------------------------- | -------------------------------------------------------- |
| `Email`      | `vo/email`      | `New(string)`                   | Trimmed + lowercased, RFC-style regex validation         |
| `Name`       | `vo/name`       | `New(string)`                   | Trimmed, minimum 3 chars                                 |
| `Password`   | `vo/password`   | `New(plain)` / `FromHash(hash)` | Bcrypt hash (8–72 chars); `Matches(plain)` verifies      |
| `Paging`     | `vo/paging`     | `New(limit, offset)`            | Defaults limit→50, clamps negatives                      |
| `Timestamps` | `vo/timestamps` | `NewTimestamps(created, updated)` | Embeddable created/updated pair; `Touch()` bumps updated |

```go
import (
    "github.com/soat13/fiapx-utils/pkg/vo/email"
    "github.com/soat13/fiapx-utils/pkg/vo/password"
    "github.com/soat13/fiapx-utils/pkg/vo/timestamps"
)

e, err := email.New("User@Example.com") // -> "user@example.com"
p, err := password.New("s3cr3t-pass")   // bcrypt-hashed; p.Matches("s3cr3t-pass") == true

type User struct {
    Email email.Email
    timestamps.Timestamps
}
```

---

### `pkg/maputil`

Generic functional helper for slices.

```go
import "github.com/soat13/fiapx-utils/pkg/maputil"

names := maputil.Map(users, func(u User) string { return u.Name })
```
