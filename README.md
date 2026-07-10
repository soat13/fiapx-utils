# fiapx-utils

## Visão Geral

Biblioteca Go de utilitários compartilhados do ecossistema de processamento de vídeos **FIAP X**. Fornece pacotes reutilizáveis para configuração da AWS, mensageria orientada a eventos (SNS/SQS), observabilidade (Datadog), helpers HTTP para o Fiber, value objects de domínio e tratamento de erros — projetada para ser importada pelos serviços (`fiapx-auth`, `fiapx-api`, `fiapx-processor`).

Este módulo **não possui binário**; é apenas uma biblioteca. Namespace `github.com/soat13/*`, Go 1.25.1.

```
go get github.com/soat13/fiapx-utils
```

---

## Pacotes

### `pkg/awscfg`

Configuração centralizada do AWS SDK v2. Suporta credenciais estáticas e endpoints customizados (útil para desenvolvimento local com LocalStack).

```go
import "github.com/soat13/fiapx-utils/pkg/awscfg"

cfg, err := awscfg.New(ctx, awscfg.Config{
    Region:      "us-east-1",
    EndpointURL: "http://localhost:4566", // opcional, para testes locais
    // AccessKeyID / SecretAccessKey / SessionToken opcionais (credenciais estáticas)
})
```

Quando `AccessKeyID`/`SecretAccessKey` estão vazios, é usada a cadeia de credenciais padrão do SDK. O `EndpointURL` é aplicado por cliente pelo pacote consumidor (SNS/SQS).

---

### `pkg/messaging`

Camada de abstração Pub/Sub para comunicação orientada a eventos entre serviços. SNS/SQS ficam por trás dessas portas, permitindo trocá-los por outro broker (ex.: RabbitMQ) através de um único adapter novo.

#### Interfaces principais

| Interface        | Métodos                              | Propósito                       |
| ---------------- | ------------------------------------ | ------------------------------- |
| `Consumer`       | `Subscribe`, `Listen`, `Stop`        | Consumir mensagens de filas     |
| `QueueSender`    | `Send`                               | Enviar mensagens para filas     |
| `TopicPublisher` | `Publish`                            | Publicar mensagens em tópicos   |
| `QueueBroker`    | combina `Consumer` + `QueueSender`   | Broker de fila completo         |

Os tipos de mensagem (`QueueMessage`, `TopicMessage`) carregam `EventName`, um `Payload` arbitrário e um `GroupID` opcional (FIFO). `Handler` é `func(ctx, Message) error`.

#### Helper genérico

```go
// Decodifica o payload de uma mensagem para qualquer tipo
event, err := messaging.DecodePayload[MyEvent](msg)
```

#### `pkg/messaging/sqs` — Broker SQS

Implementa `QueueBroker` usando AWS SQS. Faz o **desembrulho automático do envelope SNS** (extrai `Message` de uma `Notification` do SNS), normalização de nome de fila FIFO, propagação do contexto de trace do Datadog via o atributo de mensagem `_datadog`, e consumidores baseados em goroutines com encerramento gracioso.

```go
broker, err := sqs.NewBroker(ctx, awsCfg, "https://sqs.us-east-1.amazonaws.com/123456789")

// Assina um handler a uma fila (topic -> nome de fila normalizado)
broker.Subscribe("video.status", func(ctx context.Context, msg messaging.Message) error {
    return nil
})

broker.Listen(ctx) // inicia uma goroutine de polling por consumidor (não bloqueante)
defer broker.Stop() // cancela o contexto e aguarda as goroutines drenarem
```

Normalização de nome de fila: minúsculas, `.` → `-`, sufixo `.fifo` preservado (`video.status` → `video-status`).

Um **broker síncrono** executa os handlers em processo, sem AWS — útil para testes:

```go
broker := sqs.NewSyncBroker() // Send() invoca os subscribers correspondentes diretamente; Listen() é no-op
```

#### `pkg/messaging/sns` — Publisher SNS

Implementa `TopicPublisher` usando AWS SNS. O ARN do tópico é montado como `baseARN:eventName`.

```go
pub, err := sns.NewPublisher(ctx, awsCfg, "arn:aws:sns:us-east-1:123456789")

err = pub.Publish(ctx, messaging.TopicMessage{
    EventName: "video-status",
    Payload:   myEvent,
    GroupID:   aws.String("video-123"), // opcional, FIFO
})
```

---

### `pkg/telemetry`

Stack completa de observabilidade com **Datadog** — logging estruturado (zerolog), tracing APM, métricas StatsD, health checks e middleware Fiber. Uma única chamada `Setup` conecta tudo, configurada a partir de variáveis de ambiente.

```go
import "github.com/soat13/fiapx-utils/pkg/telemetry"

components := telemetry.Setup(app, dbPinger) // app é *fiber.App, dbPinger implementa DBPinger
defer telemetry.Shutdown(components)
```

Se `app` for `nil`, o middleware e as rotas de health são ignorados (útil para workers/ferramentas CLI que ainda precisam de logging e tracing).

#### O que o `Setup` registra

- **Logger** — zerolog com correlação de trace-ID do Datadog. Saída JSON em ambientes não-dev, saída console localmente. `LoggerWithTraceContext(ctx)` injeta `dd.trace_id`/`dd.span_id`.
- **Tracer** — APM do Datadog com runtime metrics (ignorado quando `DD_TRACE_ENABLED=false`).
- **Metrics** — cliente StatsD; `RecordHTTPRequest(method, route, status, duration)` emite `http.request.duration` + `http.request.count`.
- **Middleware** (quando `app` é fornecido):
  - `RequestIDMiddleware` — gera/propaga `X-Request-ID`
  - Middleware de trace Fiber do Datadog
  - `RequestLoggingMiddleware` — logging estruturado de requisição/resposta (ignora `/health*`)
  - `MetricsMiddleware` — coleta automática de métricas HTTP
- **Rotas de health** (quando `app` é fornecido): `/health`, `/health/ready`, `/health/live`, `/health/startup`.

#### Configuração (env)

| Variável            | Padrão        | Propósito                        |
| ------------------- | ------------- | -------------------------------- |
| `DD_SERVICE`        | *(vazio)*     | Nome do serviço / namespace das métricas |
| `DD_ENV`            | `development` | Tag de ambiente                  |
| `DD_VERSION`        | `1.0.0`       | Tag de versão                    |
| `DD_AGENT_HOST`     | `localhost`   | Host do agente Datadog           |
| `DD_DOGSTATSD_PORT` | `8125`        | Porta do StatsD                  |
| `DD_TRACE_ENABLED`  | `true`        | Liga/desliga o tracing APM       |
| `LOG_LEVEL`         | `info`        | Nível do zerolog                 |

---

### `pkg/dynamo`

Adapter de health-check do DynamoDB que implementa `telemetry.DBPinger`. O `PingContext` chama `DescribeTable` na tabela configurada.

```go
import "github.com/soat13/fiapx-utils/pkg/dynamo"

pinger := dynamo.NewPinger(dynamodbClient, "fiapx-auth-users")
components := telemetry.Setup(app, pinger)
```

---

### `pkg/fiberx`

Utilitários para o framework web [Fiber](https://gofiber.io/).

#### Error Handler

Handler global de erros que mapeia erros de aplicação (via `pkg/error`) para respostas HTTP. Integra com o `go-playground/validator` para respostas estruturadas de erro de validação (422).

```go
import "github.com/soat13/fiapx-utils/pkg/fiberx"

errorHandler := fiberx.NewErrorHandler(*errorResolver, validate)
app := fiber.New(fiber.Config{ErrorHandler: errorHandler.Handle})
```

Falhas de validação retornam `{"code":"INVALID_BODY","message":...,"errors":[{"field","message"}]}`; erros não mapeados retornam um `500 INTERNAL_ERROR` genérico.

#### Parâmetro de ID

```go
id, err := fiberx.GetUuidParam(c, "id") // faz parse do param de rota UUID, retorna ErrInvalidID em caso de falha
```

#### Paginação

```go
p := fiberx.NewPagination(c, 50, 0) // extrai limit/offset da query string -> *paging.Paging
```

---

### `pkg/error`

Registro de erros que mapeia erros de domínio para códigos de status HTTP.

```go
import errorHelper "github.com/soat13/fiapx-utils/pkg/error"

resolver := errorHelper.NewErrorResolver()
resolver.RegisterHTTPNotFoundError(ErrUserNotFound)
resolver.RegisterHTTPConflictError(ErrDuplicateUser)
resolver.RegisterHTTPUnauthorizedError(ErrInvalidCredentials)
resolver.RegisterHTTPBadRequestError(ErrBadInput)
resolver.RegisterHTTPUnprocessableError(ErrUnprocessable)

info, found := resolver.Resolve(err) // info.PrivateCode = status HTTP, info.PublicCode = err.Error()
```

Consumido pelo `fiberx.ErrorHandler` para traduzir erros em respostas.

---

### `pkg/vo` — Value Objects

Value objects orientados a domínio com validação embutida. Cada um é construído com `New(value)`, retornando o value object ou um erro de validação.

| Value Object | Pacote          | Construtor                        | Regras                                                        |
| ------------ | --------------- | --------------------------------- | ------------------------------------------------------------- |
| `Email`      | `vo/email`      | `New(string)`                     | Trim + minúsculas, validação por regex no estilo RFC          |
| `Name`       | `vo/name`       | `New(string)`                     | Trim, mínimo de 3 caracteres                                  |
| `Password`   | `vo/password`   | `New(plain)` / `FromHash(hash)`   | Hash bcrypt (8–72 caracteres); `Matches(plain)` verifica      |
| `Paging`     | `vo/paging`     | `New(limit, offset)`              | Limit padrão→50, clampa valores negativos                     |
| `Timestamps` | `vo/timestamps` | `NewTimestamps(created, updated)` | Par created/updated embutível; `Touch()` atualiza o updated   |

```go
import (
    "github.com/soat13/fiapx-utils/pkg/vo/email"
    "github.com/soat13/fiapx-utils/pkg/vo/password"
    "github.com/soat13/fiapx-utils/pkg/vo/timestamps"
)

e, err := email.New("User@Example.com") // -> "user@example.com"
p, err := password.New("s3cr3t-pass")   // hash bcrypt; p.Matches("s3cr3t-pass") == true

type User struct {
    Email email.Email
    timestamps.Timestamps
}
```

---

### `pkg/maputil`

Helper funcional genérico para slices.

```go
import "github.com/soat13/fiapx-utils/pkg/maputil"

names := maputil.Map(users, func(u User) string { return u.Name })
```
