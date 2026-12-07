# xxl-job-sdk-go

面向 XXL-JOB 3.1.1 的非官方 Go SDK，包含 Executor 和 Admin API Client。

本项目来源于 [it512/xxl-job-exec](https://github.com/it512/xxl-job-exec) 的社区 fork，并参考了[xxl-job-executor-go](https://github.com/xxl-job/xxl-job-executor-go)。它不是 XXL-JOB 官方 Go SDK。

## 配置职责边界

SDK 核心只接收配置对象，不负责读取配置文件。

```text
业务工程读取 JSON、YAML、环境变量、ConfigMap、Nacos、Apollo、Vault 等
        ↓
业务工程构造 executor.Config 或 adminclient.Config
        ↓
调用 executor.New(...) 或 adminclient.New(...)
```

SDK 包内部不会：

- 读取 `config.local.json` 或 `config.example.json`。
- 读取 `XXL_JOB_CONFIG_FILE`。
- 读取 `XXL_JOB_ADMIN_CONFIG_FILE`。
- 自动搜索当前目录、用户目录或 Module Cache。
- 自动读取 Nacos、Apollo、Vault 或 Kubernetes ConfigMap。

README 中出现的环境变量和 JSON 文件读取逻辑，全部位于 `examples/` 示例业务程序。业务工程可以使用任意配置框架，最终只需要向 SDK 传入`executor.Config` 或 `adminclient.Config`。

实际业务工程通常已经使用 `application.yml`、`application.yaml` 或其他 YAML配置文件，可以继续使用项目现有的 YAML 解析器和配置管理方式，再把读取结果映射为 SDK 的 `Config` 对象。本仓库使用 JSON 只是为了保持示例零第三方依赖，不代表 SDK 只支持 JSON，也不要求业务工程新增 JSON 配置。

## 0. 协议范围

本 SDK 包含两个独立模块：

- `executor`：实现 Admin 调 Executor 的协议，并向 Admin 注册和 Callback。
- `adminclient`：使用服务账号调用 Admin 管理接口，操作 Job 和 JobLog。

可以把交互分成两个方向：

### Admin 调 Executor

SDK 提供并鉴权以下入站 HTTP 接口：

- `POST /run`：接收调度并执行 Handler。
- `POST /kill`：停止指定 JobID 的运行任务。
- `POST /log`：向 Admin 提供按 LogID 查询日志的能力。
- `POST /beat`：Executor 心跳检测。
- `POST /idleBeat`：查询指定 JobID 是否空闲。

上表中的路径是 SDK 内部相对路径。例如调用 `Handle("/xxl-job")` 后，Admin实际访问的是 `/xxl-job/run`、`/xxl-job/kill` 等完整路径。

### Executor 调 Admin

SDK 会主动调用以下 Admin 接口：

- `POST /api/registry`：注册 Executor，并每 20 秒发送注册心跳。
- `POST /api/registryRemove`：停止时注销 Executor。
- `POST /api/callback`：任务执行完成后回调结果。

### Admin API Client

有时会在业务工程内部进行简易的 job 操作，比如启动、停止等，于是便有了此模块。但是对于创建、编辑等复杂操作，建议还是使用xxl-job-admin的UI操作。

`adminclient` 实现以下常见操作：

- 服务账号登录、退出和 Cookie 会话恢复。
- 分页查询 Job、按 JobGroup 查找 Job。
- 创建、修改和删除 Job。
- 启动、停止调度和手动触发 Job。
- 查询下次预计触发时间。
- 查询调度日志和 Executor 日志。
- 查询最新运行日志并终止正在运行的执行。

不实现执行器分组、用户、Dashboard、日志清理和 GLUE 编辑器管理。执行器分组继续由 XXL-JOB「执行器管理」页面维护，SDK 只接收外部配置的 `jobGroupID`。

Admin 的普通用户登录 Session/Cookie 与 Executor 使用的
`XXL-JOB-ACCESS-TOKEN` 也不是同一种认证机制。

## 1. 版本支持

| 项目             | 支持范围      | 说明                                      |
| ---------------- | ------------- | ----------------------------------------- |
| Go               | 1.25.1 及以上 | 最低版本由 `go.mod` 约束                |
| XXL-JOB          | 3.1.1         | 当前按 3.1.1 Executor 协议实现            |
| XXL-JOB 2.x      | 不支持        | 不承诺协议兼容                            |
| Admin API Client | 已实现        | 管理 Job 和 JobLog，不管理 Executor Group |

核心 SDK 只依赖 Go 标准库。使用默认 HTTP Client 时不需要 CGO。

## 2. 安装 SDK

```powershell
go get github.com/solan30003/xxl-job-sdk-go@latest
```

发布版本后建议锁定明确版本：

```powershell
go get github.com/solan30003/xxl-job-sdk-go@v1.0.0
```

在代码中导入：

```go
import (
    "github.com/solan30003/xxl-job-sdk-go/adminclient"
    "github.com/solan30003/xxl-job-sdk-go/executor"
    "github.com/solan30003/xxl-job-sdk-go/protocol"
)
```

如果项目被推送到其他 GitHub 用户或仓库名下，需要同步修改 `go.mod` 的`module` 和所有 import 路径。

本 README 后续的 JSON 配置示例主要用于完整展示字段和零依赖运行示例。实际业务工程一般沿用已有 YAML 配置，例如：

```yaml
xxl_job:
  admin_urls:
    - http://xxl-job-admin.internal/xxl-job-admin
  executor_url: http://order-service:10010/xxl-job
  registry_key: order-service
  access_token: replace-with-secret

xxl_job_admin:
  base_url: http://xxl-job-admin.internal/xxl-job-admin
  username: service-account
  password: replace-with-secret
  timezone: Asia/Shanghai
  job_group_id: 12
```

业务工程负责解析 YAML 并构造 `executor.Config` 和 `adminclient.Config`。

## 3. 配置文件与配置项

### 3.1 配置文件放在哪里

Executor SDK 不读取配置文件，也不会从 XXL-JOB Admin 读取 Token。配置文件属于业务工程，应由业务工程读取后构造 `executor.Config`。

以下内容只适用于本仓库的 `examples/basic` 示例程序：

在本 SDK 仓库中运行示例时，配置文件放在：

```text
examples/basic/config.local.json
```

该文件已被 `.gitignore` 忽略。可以复制模板：

```powershell
Copy-Item examples/basic/config.example.json examples/basic/config.local.json
```

集成到业务工程后，推荐放在业务工程自己的配置目录：

```text
my-service/
├── configs/
│   ├── xxl-job.example.json
│   └── xxl-job.local.json
├── cmd/server/main.go
└── go.mod
```

通过环境变量指定实际配置路径：

```powershell
$env:XXL_JOB_CONFIG_FILE = "configs/xxl-job.local.json"
```

`XXL_JOB_CONFIG_FILE` 是 `examples/basic` 自己定义的环境变量，不是
`executor` SDK 的配置。调用 `executor.New(executor.Config{...})` 时，SDK 不会读取这个变量。

不要依赖 Go Module Cache 中 SDK 目录下的文件。模块缓存通常是只读的，并且不会随业务二进制一起部署。

生产环境推荐使用以下方式之一：

- 普通服务器：`/etc/my-service/xxl-job.json`
- Docker：挂载到 `/etc/my-service/xxl-job.json`
- Kubernetes：非敏感项使用 ConfigMap，Token 使用 Secret 环境变量
- 配置中心或 Secret Manager：启动时读取并构造 `executor.Config`

真实 `accessToken` 不应提交到 GitHub。

### 3.2 最小配置示例

```json
{
  "adminURLs": [
    "http://127.0.0.1:8080/xxl-job-admin"
  ],
  "executorURL": "http://127.0.0.1:10010/xxl-job",
  "registryKey": "order-service",
  "accessToken": "replace-with-xxl-job-admin-access-token"
}
```

说明：

- `executorURL` 必须是 Admin 能够访问的地址。
- URL 中的路径必须与实际挂载的 Handler 路径一致。
- `accessToken` 必须与 Admin 的 `xxl.job.accessToken` 完全一致。
- 示例省略了可选字段，省略后使用 SDK 默认值。

### 3.3 配置项

| 字段                     | 必填     | 默认值    | 说明                                     |
| ------------------------ | -------- | --------- | ---------------------------------------- |
| `adminURLs`            | 是       | 无        | Admin 集群地址列表，允许多个地址         |
| `executorURL`          | 是       | 无        | Admin 可访问的 Executor 基础 URL         |
| `registryKey`          | 是       | 无        | 执行器分组名称                           |
| `accessToken`          | 条件必填 | 无        | 与 Admin 的 `xxl.job.accessToken` 一致 |
| `allowUnauthenticated` | 否       | `false` | 仅显式允许空 Token 时设为 `true`       |
| `registryInterval`     | 否       | `20s`   | 注册心跳间隔                             |
| `httpTimeout`          | 否       | `10s`   | 单次 Admin 请求超时                      |
| `callbackAttempts`     | 否       | `3`     | Callback 最大尝试次数                    |
| `callbackRetryDelay`   | 否       | `500ms` | Callback 重试间隔                        |
| `serialQueueCapacity`  | 否       | `64`    | 单 JobID 串行队列容量                    |
| `maxRequestBodySize`   | 否       | `1 MiB` | 入站请求体最大字节数                     |
| `shutdownTimeout`      | 否       | `30s`   | `Stop` 无截止时间时的兜底超时          |

`accessToken` 默认必填。只有
`allowUnauthenticated=true` 且 `accessToken` 为空时才允许无认证模式，生产环境不应开启。

使用标准库 `encoding/json` 解析到 `executor.Config` 时，`time.Duration`字段按纳秒整数解析。通常建议省略可选时长字段，使用 SDK 默认值。

## 4. 使用示例

### 4.1 读取配置文件

```go
package main

import (
    "encoding/json"
    "fmt"
    "os"

    "github.com/solan30003/xxl-job-sdk-go/executor"
)

func loadConfig() (executor.Config, error) {
    path := os.Getenv("XXL_JOB_CONFIG_FILE")
    if path == "" {
        return executor.Config{}, fmt.Errorf("XXL_JOB_CONFIG_FILE is required")
    }

    content, err := os.ReadFile(path)
    if err != nil {
        return executor.Config{}, fmt.Errorf("read config: %w", err)
    }

    var cfg executor.Config
    if err := json.Unmarshal(content, &cfg); err != nil {
        return executor.Config{}, fmt.Errorf("decode config: %w", err)
    }

    // 推荐使用 Secret 环境变量覆盖文件中的 Token。
    if token := os.Getenv("XXL_JOB_ACCESS_TOKEN"); token != "" {
        cfg.AccessToken = token
    }
    return cfg, nil
}
```

### 4.2 注册任务并启动 Executor

```go
package main

import (
    "context"
    "errors"
    "log/slog"
    "net"
    "net/http"
    "os"
    "os/signal"
    "syscall"
    "time"

    "github.com/solan30003/xxl-job-sdk-go/executor"
)

func main() {
    cfg, err := loadConfig()
    if err != nil {
        panic(err)
    }

    signalCtx, stopSignals := signal.NotifyContext(
        context.Background(),
        os.Interrupt,
        syscall.SIGTERM,
    )
    defer stopSignals()

    exec, err := executor.New(cfg, executor.WithLogger(slog.Default()))
    if err != nil {
        panic(err)
    }

    if err := exec.RegisterTask("order.sync", func(ctx context.Context, task *executor.Task) error {
        var param struct {
            OrderID int64 `json:"orderID"`
        }
        if err := task.BindParams(&param); err != nil {
            return err
        }

        // 业务任务必须响应 Context 取消和超时。
        select {
        case <-ctx.Done():
            return ctx.Err()
        default:
        }

        slog.Info("sync order", "jobID", task.ID, "orderID", param.OrderID)
        return nil
    }); err != nil {
        panic(err)
    }

    handler, err := exec.Handle("/xxl-job")
    if err != nil {
        panic(err)
    }

    mux := http.NewServeMux()
    mux.Handle("/xxl-job/", handler)

    listener, err := net.Listen("tcp", ":10010")
    if err != nil {
        panic(err)
    }

    server := &http.Server{
        Handler:           mux,
        ReadHeaderTimeout: 5 * time.Second,
    }
    go func() {
        _ = server.Serve(listener)
    }()

    // 必须先监听端口，再向 Admin 注册 Executor。
    if err := exec.Start(); err != nil {
        panic(err)
    }

    <-signalCtx.Done()

    serverCtx, cancelServer := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancelServer()
    serverErr := server.Shutdown(serverCtx)

    executorCtx, cancelExecutor := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancelExecutor()
    executorErr := exec.Stop(executorCtx)
    if err := errors.Join(serverErr, executorErr); err != nil {
        slog.Error("shutdown failed", "error", err)
    }
}
```

完整示例位于 [examples/basic/main.go](examples/basic/main.go)。

### 4.3 Admin 中的 Handler 配置

在 XXL-JOB Admin 中创建任务时：

```text
运行模式：BEAN
JobHandler：order.sync
任务参数：{"orderID":10001}
```

`JobHandler` 必须与 `exec.RegisterTask("order.sync", ...)` 的名称完全一致。

### 4.4 日志查询

默认 LogHandler 只返回占位内容。生产环境应通过
`executor.WithLogHandler` 接入按 LogID 查询的日志存储：

```go
exec, err := executor.New(
    cfg,
    executor.WithLogger(slog.Default()),
    executor.WithLogHandler(myLogHandler),
)
```

### 4.5 参数解析

任务函数可以通过 `Task.BindParams` 解析 Admin 传入的任务参数：

```go
var param struct {
    OrderID int64 `json:"orderID"`
}
if err := task.BindParams(&param); err != nil {
    return err
}
```

## 5. Admin API Client

Admin Client 使用专用 Admin 服务账号登录，不使用 Executor 的`XXL-JOB-ACCESS-TOKEN`。

### 5.1 Admin Client 配置

`adminclient` SDK 同样不读取配置文件。

业务工程一般会把 Admin Client 配置放入已有的
`application.yml` / `application.yaml`，例如：

```yaml
xxl_job_admin:
  base_url: http://xxl-job-admin.internal/xxl-job-admin
  username: service-account
  password: replace-with-secret
  timezone: Asia/Shanghai
  job_group_id: 12
```

再由业务工程解析 YAML 并构造 `adminclient.Config` 和 `jobGroupID`。

示例配置位于：

```text
examples/adminclient/config.example.json
examples/adminclient/config.local.json
```

本地配置已被 `.gitignore` 忽略。通过以下环境变量指定配置和凭据：

```text
XXL_JOB_ADMIN_CONFIG_FILE
XXL_JOB_ADMIN_USERNAME
XXL_JOB_ADMIN_PASSWORD
```

以上变量由 `examples/adminclient` 示例程序读取。调用
`adminclient.New(adminclient.Config{...})` 时，SDK 不会读取
`XXL_JOB_ADMIN_CONFIG_FILE`。

账号密码优先从环境变量或 Secret Manager 注入，配置文件不应提交真实密码。

```powershell
Copy-Item examples/adminclient/config.example.json examples/adminclient/config.local.json
$env:XXL_JOB_ADMIN_CONFIG_FILE = "examples/adminclient/config.local.json"
$env:XXL_JOB_ADMIN_USERNAME = "service-account"
$env:XXL_JOB_ADMIN_PASSWORD = "secret"
go run ./examples/adminclient
```

### 5.2 Admin Client 使用

```go
location, err := time.LoadLocation("Asia/Shanghai")
if err != nil {
    return err
}

client, err := adminclient.New(adminclient.Config{
    BaseURL:  "https://xxl-job-admin.example.com/xxl-job-admin",
    Username: os.Getenv("XXL_JOB_ADMIN_USERNAME"),
    Password: os.Getenv("XXL_JOB_ADMIN_PASSWORD"),
    Location: location,
})
if err != nil {
    return err
}

ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
defer cancel()

if err := client.Login(ctx); err != nil {
    return err
}
defer client.Logout(context.Background())

// 由运维配置提供，SDK 不管理执行器分组。
jobGroupID := 12

page, err := client.PageJobs(ctx, adminclient.PageRequest{
    Start:  0,
    Length: 20,
}, adminclient.JobFilter{
    JobGroup:      jobGroupID,
    TriggerStatus: adminclient.JobTriggerStatusFilterAll,
})
if err != nil {
    return err
}

jobID, err := client.CreateJob(ctx, adminclient.CreateJobRequest{
    JobGroup:        jobGroupID,
    JobDesc:         "order.sync",
    Author:          "order-service",
    ScheduleType:    adminclient.ScheduleTypeCron,
    ScheduleConf:    "0 0 2 * * ?",
    ExecutorHandler: "order.sync",
})
if err != nil {
    return err
}

job, err := client.GetJob(ctx, jobGroupID, jobID)
if err != nil {
    return err
}

// UpdateJob 是全量更新，必须保留未修改字段。
if err := client.UpdateJob(ctx, adminclient.UpdateJobRequest{
    ID:                     job.ID,
    JobGroup:               job.JobGroup,
    JobDesc:                job.JobDesc,
    Author:                 job.Author,
    AlarmEmail:             job.AlarmEmail,
    ScheduleType:           job.ScheduleType,
    ScheduleConf:           "0 0 3 * * ?",
    MisfireStrategy:        job.MisfireStrategy,
    ExecutorRouteStrategy:  job.ExecutorRouteStrategy,
    ExecutorHandler:        job.ExecutorHandler,
    ExecutorParam:          job.ExecutorParam,
    ExecutorBlockStrategy:  job.ExecutorBlockStrategy,
    ExecutorTimeout:        job.ExecutorTimeout,
    ExecutorFailRetryCount: job.ExecutorFailRetryCount,
    GlueType:               job.GlueType,
    GlueRemark:             job.GlueRemark,
    ChildJobID:             job.ChildJobID,
}); err != nil {
    return err
}

if err := client.StartJob(ctx, jobID); err != nil {
    return err
}
if err := client.StopJob(ctx, jobID); err != nil {
    return err
}
if err := client.TriggerJob(ctx, adminclient.TriggerJobRequest{
    JobID:         jobID,
    ExecutorParam: `{"orderID":10001}`,
}); err != nil {
    return err
}
```

删除 Job 必须确认现有 JobDesc：

```go
err := client.DeleteJob(ctx, adminclient.DeleteJobRequest{
    JobGroup:       jobGroupID,
    JobID:          jobID,
    ConfirmJobDesc: "order.sync",
})
```

`DeleteJob` 会同时删除历史调度日志和 GLUE 历史，调用方必须执行明确的业务确认。

查询并终止当前运行：

```go
if err := client.CancelRunningJob(ctx, adminclient.CancelRunningJobRequest{
    JobGroup: jobGroupID,
    JobID:    jobID,
}); err != nil {
    if errors.Is(err, adminclient.ErrNoRunningExecution) {
        return nil
    }
    return err
}
```

### 5.3 会话和权限

- `New` 不发起网络请求。
- 首次受保护操作自动登录。
- 遇到 302 `/toLogin` 自动重新登录并重试一次。
- `Logout` 后不会隐式重新登录，必须再次调用 `Login`。
- Cookie 只保存在内存，不持久化。
- 密码、Cookie 不会写入日志。
- Admin Client 不提供 `/jobgroup/*` 操作。

生产环境建议使用角色 `0` 专用服务账号，并在 Admin 中配置允许的执行器分组权限。执行器分组由运维人员在 XXL-JOB UI 中维护，业务配置只保存 `jobGroupID`。

## 上线检查

- Admin 和 Executor 的 `accessToken` 必须一致。
- 生产环境应使用 HTTPS 或可信内网传输 Token。
- `executorURL` 必须与 Handler 挂载路径一致。
- 必须先完成端口监听，再调用 `exec.Start()`。
- 业务任务必须响应 `context.Context` 的取消和超时。
- 生产环境必须配置实际的 LogHandler。
- `Stop` 应传入带截止时间的 Context。
- 已排队的 `SERIAL_EXECUTION` 任务在停止或取消时会提交失败 Callback。
- Admin Client 必须使用专用服务账号，并与 Executor `accessToken` 分开管理。
- Admin Client 同时支持 HTTP 和 HTTPS，生产环境推荐 HTTPS，可信内部系统可使用 HTTP。
- Admin Client 不管理执行器分组，`jobGroupID` 必须来自可信配置。
- `DeleteJob` 必须通过 JobGroup、JobID 和 JobDesc 三重确认。

## 本地验证

```powershell
gofmt -w .
go vet ./...
go test -shuffle=on ./...
go test -race -shuffle=on ./...
```

`go test -race` 需要可用的 C 编译器。Linux CI 会执行竞态检查。

真实 Admin API 集成测试使用独立 build tag：

```powershell
$env:XXL_JOB_ADMIN_URL = "https://127.0.0.1:8080/xxl-job-admin"
$env:XXL_JOB_ADMIN_USERNAME = "service-account"
$env:XXL_JOB_ADMIN_PASSWORD = "secret"
$env:XXL_JOB_ADMIN_JOB_GROUP_ID = "12"
go test -tags=integration ./adminclient
```

集成测试只创建带唯一名称的临时 Job，并在结束时删除，不修改执行器分组或现有 Job。
