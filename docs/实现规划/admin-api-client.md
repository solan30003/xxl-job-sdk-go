# XXL-JOB Admin API Client 实现规划

> 状态：首期已实施
>
> 分析基线：XXL-JOB `3.1.1`
>
> 调研日期：2026-12-07
>
> 目标模块：`adminclient`

## 1. 目标

为业务系统提供一套 Go 语言 Admin Client，用于完成常见的 XXL-JOB 调度配置
操作，而不是复制或替代 XXL-JOB 管理 UI。

首期目标：

1. 服务账号登录和会话维护。
2. 查询 Job。
3. 创建、修改和删除 Job。
4. 启动和停止 Job 调度。
5. 手动触发 Job。
6. 查询运行日志，并终止正在运行的执行。
7. 计算下一次预计触发时间。
8. 提供类型安全、可测试、可观测的 Go API。

非目标：

1. 不实现 Admin UI 页面。
2. 不实现用户、角色和权限管理。
3. 不实现 Dashboard 图表。
4. 不实现 GLUE 在线编辑器的完整功能。
5. 不直接访问 XXL-JOB 数据库。
6. 不承诺 Admin UI API 跨大版本稳定。
7. 不把 Admin Client 和 Executor 协议混在同一个包中。
8. 不持久化业务用户与 Job 的关联关系。
9. 不创建业务侧用户、权限、审计或 Job 映射数据库表。
10. 不管理、查询或修改 XXL-JOB 执行器分组。

## 2. 官方源码分析结论

本次分析基于 XXL-JOB `3.1.1` 官方源码：

```text
xxl-job-admin/src/main/java/com/xxl/job/admin/controller/
xxl-job-admin/src/main/java/com/xxl/job/admin/controller/interceptor/
xxl-job-admin/src/main/java/com/xxl/job/admin/core/model/
xxl-job-admin/src/main/java/com/xxl/job/admin/service/impl/
```

官方源码：

```text
https://github.com/xuxueli/xxl-job/tree/3.1.1
```

关键结论：

1. Admin 管理接口不是独立、稳定、公开的 OpenAPI，而是 Admin UI 使用的
   Spring MVC Controller。
2. 管理接口和 Executor 通信接口是两套完全不同的 API。
3. `XXL-JOB-ACCESS-TOKEN` 只保护 `/api/callback`、`/api/registry`、
   `/api/registryRemove`，不能用于 `/jobinfo`、`/joblog`、`/jobgroup`。
4. 管理接口默认走登录 Cookie：

   ```text
   XXL_JOB_LOGIN_IDENTITY
   ```

5. 未登录访问管理接口时，Admin 返回 HTTP `302`，重定向到 `/toLogin`。
6. 管理接口大多使用 `application/x-www-form-urlencoded`，不是 JSON。
7. Admin 返回体大量使用 `ReturnT<T>`：

   ```json
   {
     "code": 200,
     "msg": "",
     "content": {}
   }
   ```

8. 分页接口不使用 `ReturnT`，直接返回：

   ```json
   {
     "recordsTotal": 100,
     "recordsFiltered": 100,
     "data": []
   }
   ```

## 3. API 分类

### 3.1 Executor 通信 API

由当前 `executor` 和 `internal/transport` 负责：

```text
POST /api/callback
POST /api/registry
POST /api/registryRemove
```

认证方式：

```text
XXL-JOB-ACCESS-TOKEN
```

该部分不从 Executor 包迁入 Admin Client。

### 3.2 Admin 管理 API

由新增 `adminclient` 负责：

```text
/login
/logout
/jobinfo/*
/joblog/*
/jobgroup/*
/jobcode/*
/user/*
```

认证方式：

```text
用户名
+ 密码
+ XXL_JOB_LOGIN_IDENTITY Cookie
```

### 3.3 不在首期范围内

```text
/user/*         用户管理
/             Dashboard
/chartInfo     Dashboard 图表
/jobcode/*     GLUE 在线编辑
/jobgroup/*    执行器分组管理，由 XXL-JOB UI 和运维流程负责
```

## 4. API 语义约定

### 4.1 启停、触发、取消和删除

业务系统最容易混淆以下操作，必须在 API 命名和文档中明确区分：

| 业务动作 | Admin 接口 | 语义 |
| --- | --- | --- |
| 启动调度 | `/jobinfo/start` | 将 `triggerStatus` 设置为运行中 |
| 停止调度 | `/jobinfo/stop` | 停止后续自动调度，不终止当前执行 |
| 手动触发 | `/jobinfo/trigger` | 立即提交一次执行 |
| 终止运行 | `/joblog/logKill` | 按调度日志 ID 终止当前执行 |
| 删除 Job | `/jobinfo/remove` | 删除 Job、历史日志和 GLUE 历史 |

推荐 Go API 名称：

```text
StartJob
StopJob
TriggerJob
CancelRunningJob
DeleteJob
```

禁止使用含义模糊的 `CancelJob`，因为它无法区分停止调度和终止运行。

### 4.2 取消运行需要 LogID

官方没有提供“按 JobID 直接终止运行”的管理接口。

`/joblog/logKill` 的参数是调度日志主键：

```text
id = XxlJobLog.id
```

因此 `CancelRunningJob` 必须执行：

1. 查询 `jobId` 对应且 `logStatus=3` 的最新运行日志。
2. 取出日志 `id`。
3. 调用 `/joblog/logKill`。

如果查询和终止之间任务已经结束，Admin 返回失败；Client 返回 `APIError`，
调用方可以重新查询运行日志确认最终状态。

实现参数固定为：

```text
PageRequest{Start: 0, Length: 1}
JobLogFilter{JobGroup: request.JobGroup, JobID: request.JobID, Status: JobLogStatusFilterRunning}
```

查询结果为空时直接返回 `ErrNoRunningExecution`。找到日志后使用日志主键调用
`/joblog/logKill`，不得自动重试。

### 4.3 TriggerJob 参数覆盖

`/jobinfo/trigger` 要求提交：

```text
id
executorParam
addressList
```

Admin 不会自动读取 Job 当前参数后再触发，UI 会先把 Job 当前
`executorParam` 填回表单。因此 Client 应提供：

```text
TriggerJob(jobID, executorParam, addressList)
```

如果调用方希望沿用 Job 配置参数，应先读取 Job，再显式传入其
`executorParam`，避免意外使用空参数。

## 5. 接口矩阵与分期

### 5.1 登录与会话

| Client 方法 | Admin 路径 | 表单参数 | 说明 |
| --- | --- | --- | --- |
| `Login` | `POST /login` | `userName`, `password`, `ifRemember` | 写入登录 Cookie |
| `Logout` | `POST /logout` | 无 | 清理 Cookie |
| `EnsureSession` | 内部 | 无 | 检查或恢复登录会话 |

### 5.2 Job

| Client 方法 | Admin 路径 | 关键参数 | 说明 |
| --- | --- | --- | --- |
| `PageJobs` | `POST /jobinfo/pageList` | `start`, `length`, 过滤字段 | 分页查询 Job |
| `GetJob` | 查询实现 | `jobGroup`, `jobID` | 官方无直接 loadById，需要分页查找 |
| `CreateJob` | `POST /jobinfo/add` | Job 全字段 | 返回新 JobID |
| `UpdateJob` | `POST /jobinfo/update` | Job 全字段 | 全量更新 |
| `DeleteJob` | `POST /jobinfo/remove` | `id` | 首期提供，高危操作，同时删除历史日志 |
| `StartJob` | `POST /jobinfo/start` | `id` | 启动自动调度 |
| `StopJob` | `POST /jobinfo/stop` | `id` | 停止自动调度 |
| `TriggerJob` | `POST /jobinfo/trigger` | `id`, `executorParam`, `addressList` | 手动触发一次 |
| `NextTriggerTimes` | `POST /jobinfo/nextTriggerTime` | `scheduleType`, `scheduleConf` | 返回最多 5 个时间 |

`PageJobs` 虽然部分 Controller 参数写了默认值，但实际要求同时提交：

```text
start
length
jobGroup
triggerStatus
jobDesc
executorHandler
author
```

Client 应对无过滤条件使用空字符串并显式发送，避免依赖不同版本的参数绑定行为。

### 5.3 JobLog

| Client 方法 | Admin 路径 | 关键参数 | 说明 |
| --- | --- | --- | --- |
| `PageJobLogs` | `POST /joblog/pageList` | 分页、Job、状态、时间范围 | 查询调度日志 |
| `GetJobLogContent` | `POST /joblog/logDetailCat` | `logId`, `fromLineNum` | 代理 Executor 日志 |
| `CancelRunningJob` | `POST /joblog/logKill` | `JobGroup`, `JobID`，最终提交日志 `id` | 先查运行日志再终止 |
| `CancelJobLog` | `POST /joblog/logKill` | `logID` | 按已知 LogID 终止执行 |
| `ClearJobLogs` | `POST /joblog/clearLog` | `jobGroup`, `jobId`, `type` | 阶段 3 危险操作 |

`PageJobLogs` 应始终提交：

```text
start
length
jobGroup
jobId
logStatus
filterTime
```

`logStatus` 取值：

```text
-1 全部
 1 成功
 2 失败
 3 运行中
```

这是 Admin 线协议值。Go 公开过滤类型使用零值安全的枚举，在传输层转换：

```text
JobLogStatusFilterAll     -> -1
JobLogStatusFilterSuccess -> 1
JobLogStatusFilterFailed  -> 2
JobLogStatusFilterRunning -> 3
```

### 5.4 JobGroup（不纳入 SDK）

`3.1.1` 中 `/jobgroup` 相关接口全部标记为：

```text
@PermissionLimit(adminuser = true)
```

执行器分组属于 XXL-JOB 运维管理功能，继续由 Admin UI 使用。Admin Client
不提供 `/jobgroup/*` 查询或写接口，也不定义 `JobGroup` 管理模型。

业务调用方通过自己的部署配置取得已存在的 `jobGroupID`，例如：

```text
XXL_JOB_ORDER_GROUP_ID=12
```

该 ID 只作为 `CreateJobRequest.JobGroup`、`GetJob` 和日志过滤参数使用。
SDK 负责校验 ID 数值和 Job 归属，不负责创建或维护执行器分组。

### 5.5 GLUE

`/jobcode/save` 只对非 `BEAN` Job 有意义。当前 Go Executor 使用
`BEAN + executorHandler`，因此 GLUE 编辑放到后续阶段，首期不实现。

## 6. 核心数据模型

### 6.1 Job

Job 模型至少需要覆盖以下字段：

```text
id
jobGroup
jobDesc
author
alarmEmail
scheduleType
scheduleConf
misfireStrategy
executorRouteStrategy
executorHandler
executorParam
executorBlockStrategy
executorTimeout
executorFailRetryCount
glueType
glueSource
glueRemark
childJobId
triggerStatus
triggerLastTime
triggerNextTime
addTime
updateTime
```

创建和修改建议使用独立请求模型：

```text
CreateJobRequest
UpdateJobRequest
```

这样可以避免把服务端维护字段，例如 `triggerStatus`、`addTime`，错误地当成
创建参数。更新接口可以接收完整 `Job`，但必须校验 `id` 和 `jobGroup`。

读取模型：

```go
type Job struct {
    ID                     int                     `json:"id"`
    JobGroup               int                     `json:"jobGroup"`
    JobDesc                string                  `json:"jobDesc"`
    AddTime                FlexibleTime            `json:"addTime"`
    UpdateTime             FlexibleTime            `json:"updateTime"`
    Author                 string                  `json:"author"`
    AlarmEmail             string                  `json:"alarmEmail"`
    ScheduleType           ScheduleType            `json:"scheduleType"`
    ScheduleConf           string                  `json:"scheduleConf"`
    MisfireStrategy        MisfireStrategy         `json:"misfireStrategy"`
    ExecutorRouteStrategy  ExecutorRouteStrategy   `json:"executorRouteStrategy"`
    ExecutorHandler        string                  `json:"executorHandler"`
    ExecutorParam          string                  `json:"executorParam"`
    ExecutorBlockStrategy  ExecutorBlockStrategy   `json:"executorBlockStrategy"`
    ExecutorTimeout        int                     `json:"executorTimeout"`
    ExecutorFailRetryCount int                     `json:"executorFailRetryCount"`
    GlueType               GlueType                `json:"glueType"`
    GlueSource             string                  `json:"glueSource"`
    GlueRemark             string                  `json:"glueRemark"`
    GlueUpdateTime         FlexibleTime            `json:"glueUpdatetime"`
    ChildJobID             string                  `json:"childJobId"`
    TriggerStatus          TriggerStatus           `json:"triggerStatus"`
    TriggerLastTime        int64                   `json:"triggerLastTime"`
    TriggerNextTime        int64                   `json:"triggerNextTime"`
}
```

### 6.2 JobLog

```text
id
jobGroup
jobId
executorAddress
executorHandler
executorParam
executorShardingParam
executorFailRetryCount
triggerTime
triggerCode
triggerMsg
handleTime
handleCode
handleMsg
alarmStatus
```

```go
type JobLog struct {
    ID                     int64        `json:"id"`
    JobGroup               int          `json:"jobGroup"`
    JobID                  int          `json:"jobId"`
    ExecutorAddress        string       `json:"executorAddress"`
    ExecutorHandler        string       `json:"executorHandler"`
    ExecutorParam          string       `json:"executorParam"`
    ExecutorShardingParam  string       `json:"executorShardingParam"`
    ExecutorFailRetryCount int          `json:"executorFailRetryCount"`
    TriggerTime            FlexibleTime `json:"triggerTime"`
    TriggerCode            int          `json:"triggerCode"`
    TriggerMsg             string       `json:"triggerMsg"`
    HandleTime             FlexibleTime `json:"handleTime"`
    HandleCode             int          `json:"handleCode"`
    HandleMsg              string       `json:"handleMsg"`
    AlarmStatus            int          `json:"alarmStatus"`
}
```

```go
type JobLogContent struct {
    FromLineNum int    `json:"fromLineNum"`
    ToLineNum   int    `json:"toLineNum"`
    LogContent  string `json:"logContent"`
    IsEnd       bool   `json:"end"`
}
```

Admin 管理接口经 Spring Jackson 将 `boolean isEnd` 序列化为 `end`。为了兼容
代理或其他实现，`JobLogContent.UnmarshalJSON` 同时接受 `end` 和 `isEnd`。

### 6.3 枚举

`scheduleType`：

```text
NONE
CRON
FIX_RATE
```

`misfireStrategy`：

```text
DO_NOTHING
FIRE_ONCE_NOW
```

`executorRouteStrategy`：

```text
FIRST
LAST
ROUND
RANDOM
CONSISTENT_HASH
LEAST_FREQUENTLY_USED
LEAST_RECENTLY_USED
FAILOVER
BUSYOVER
SHARDING_BROADCAST
```

`executorBlockStrategy`：

```text
SERIAL_EXECUTION
DISCARD_LATER
COVER_EARLY
```

`glueType`：

```text
BEAN
GLUE_GROOVY
GLUE_SHELL
GLUE_PYTHON
GLUE_PHP
GLUE_NODEJS
GLUE_POWERSHELL
```

Go 类型：

```go
type ScheduleType string
type MisfireStrategy string
type ExecutorRouteStrategy string
type ExecutorBlockStrategy string
type GlueType string
```

所有枚举值使用 Admin 返回的原始大写字符串，不做大小写自动纠正。未知值保留为
对应字符串类型，读取接口不直接报错；写接口在发送前返回参数错误。

### 6.4 时间类型

Admin 使用 Java `Date` 返回时间。为兼容 Spring Boot/Jackson 的 JSON 格式，
`adminclient` 应提供自定义时间类型，接受：

```text
RFC3339 字符串
yyyy-MM-dd HH:mm:ss 字符串
Unix 毫秒时间戳
null
```

实现约定：

1. `Config.Location` 决定无时区字符串的解析时区。
2. 默认使用 `time.Local`。
3. 生产部署必须保证该时区与 XXL-JOB Admin JVM 时区一致。
4. 无法解析的非空时间返回 `ErrInvalidResponse`，不得静默使用零值。
5. `triggerLastTime` 和 `triggerNextTime` 是 Unix 毫秒，不作为格式化时间解析。
6. `nextTriggerTime` 返回 `yyyy-MM-dd HH:mm:ss` 字符串，Client 使用
   `Config.Location` 转为 `time.Time`。

```go
type FlexibleTime struct {
    time.Time
    raw string
}
```

`FlexibleTime.UnmarshalJSON` 负责兼容字符串、Unix 毫秒和 `null`。零值表示
Admin 返回 `null`，不表示 Unix Epoch。

无时区字符串先保留原始值，Client 在完成整个响应解码后调用
`normalizeJobTimes`、`normalizeJobLogTimes`，使用 `Config.Location` 统一转换。
禁止在类型内部依赖进程级 `time.Local` 做隐式解析。

日志过滤时间 `filterTime` 必须格式化为：

```text
yyyy-MM-dd HH:mm:ss - yyyy-MM-dd HH:mm:ss
```

## 7. 认证与安全设计

### 7.1 为什么必须使用 Session/Cookie

Admin 管理接口的 Controller 没有读取 `XXL-JOB-ACCESS-TOKEN`：

```text
PermissionInterceptor
  -> LoginService.ifLogin
  -> XXL_JOB_LOGIN_IDENTITY Cookie
```

因此 Admin Client 必须使用服务账号登录，并维护 Cookie。

### 7.2 登录流程

```text
POST /login
userName=<service-account>
password=<secret>
ifRemember=on|omit
```

成功后 Admin 返回：

```text
Set-Cookie: XXL_JOB_LOGIN_IDENTITY=...
```

Client 使用内存 CookieStore 保存 Cookie。推荐只在内存中保存，不持久化。
内部 CookieStore 必须支持线程安全的 `Clear`，用于显式退出。

### 7.3 会话失效

未登录或会话失效时，Admin 返回：

```text
HTTP 302
Location: /toLogin
```

Client 必须：

1. 禁止自动跟随重定向。
2. 识别 `/toLogin`。
3. 串行化重新登录。
4. 登录成功后重试原请求一次。
5. 禁止无限重试。

登录请求被拦截器标记为 `limit=false`，不会递归触发重新登录。

### 7.4 服务账号权限

推荐创建专用服务账号：

- 只做 Job 操作：角色 `0`，`permission` 填写允许的 JobGroup ID。
- 不与非服务人员共用账号。
- 执行器分组继续由运维管理员在 XXL-JOB UI 中维护。

必须注意 `3.1.1` 的服务端权限检查并不完全一致：Job 创建、修改和手动触发会检查
JobGroup 权限，但 `/jobinfo/start`、`/jobinfo/stop`、`/jobinfo/remove` 仅依赖
登录和传入的 `id`。因此：

1. AdminClient 服务账号本身是权限边界，不能暴露给终端用户。
2. 业务系统必须从可信的 Job 映射关系取得 JobID，禁止直接接受用户提交任意 ID。
3. `DeleteJob` 必须执行 JobGroup + JobDesc 防误删校验。
4. 角色 `0` 不能被视为完整的 Job 级权限隔离。

### 7.5 安全要求

1. 生产环境推荐 HTTPS；可信内部系统可以直接使用 HTTP。
2. 不记录密码、Cookie 和登录响应中的身份 Token。
3. Cookie 只保存在内存。
4. 配置密码通过环境变量或 Secret Manager 注入。
5. 禁止自动跟随跨主机重定向。
6. 管理接口没有业务 API 专用的 CSRF Token，Admin 应限制网络访问。
7. 所有请求必须带 `context.Context` 和超时。

### 7.6 登录状态机

状态定义：

```text
anonymous
authenticated
explicitly_logged_out
```

行为约定：

1. `New` 只校验配置，不发起网络请求。
2. `anonymous` 状态第一次调用受保护方法时自动登录。
3. `Login` 执行真实登录，成功后进入 `authenticated`。
4. 受保护请求返回 302 `/toLogin` 时，自动重新登录并重试原请求一次。
5. 多个并发请求同时发现会话失效时，只允许一个 goroutine 执行登录。
6. 每个会话包含单调递增 `generation`；其他 goroutine 发现 generation
   已更新时直接重试，不重复登录。
7. `Logout` 清理 Cookie 并进入 `explicitly_logged_out`。
8. 即使 `/logout` 网络请求失败，Client 也必须清理本地 Cookie 和状态，并返回
   该网络错误。
9. `explicitly_logged_out` 状态下，受保护方法返回 `ErrLoggedOut`，不会隐式
   重新登录，直到调用方再次显式调用 `Login`。
10. Client 的登录状态由 `sync.Mutex` 和 generation 保护，可安全并发使用。

## 8. Go 包设计

建议目录：

```text
adminclient/
  client.go
  config.go
  auth.go
  job.go
  joblog.go
  models.go
  enums.go
  errors.go
  pagination.go
  *_test.go
internal/transport/
  form.go
examples/
  adminclient/
    main.go
    config.example.json
```

`adminclient` 和 `executor` 保持独立：

```text
executor      Admin -> Go Executor 的协议实现
adminclient   Go 业务系统 -> XXL-JOB Admin 的管理客户端
```

### 8.1 公开构造函数

```go
type Config struct {
    BaseURL             string
    Username            string
    Password            string
    HTTPTimeout         time.Duration
    RememberLogin       bool
    Location            *time.Location
    MaxPageSize         int
    MaxGetJobScan       int
    MaxResponseBodySize int64
}

func New(cfg Config, opts ...Option) (*Client, error)

func WithHTTPTransport(transport http.RoundTripper) Option
func WithLogger(logger *slog.Logger) Option
```

配置约定：

| 字段 | 必填 | 默认值 | 约定 |
| --- | --- | --- | --- |
| `BaseURL` | 是 | 无 | 必须是完整 `http` 或 `https` URL |
| `Username` | 是 | 无 | 专用 Admin 服务账号 |
| `Password` | 是 | 无 | 只允许从环境变量或 Secret 注入 |
| `HTTPTimeout` | 否 | `10s` | 单次 HTTP 请求超时 |
| `RememberLogin` | 否 | `false` | 是否提交 `ifRemember=on` |
| `Location` | 否 | `time.Local` | 必须与 Admin JVM 时区一致 |
| `MaxPageSize` | 否 | `100` | 单次分页最大条数 |
| `MaxGetJobScan` | 否 | `10000` | `GetJob` 最大扫描条数 |
| `MaxResponseBodySize` | 否 | `4 MiB` | 防止异常响应占满内存 |

首期只支持一个稳定 BaseURL。Admin 集群应通过 VIP、负载均衡或统一域名暴露，
避免 Cookie 域和重定向问题。

Client 内部创建并持有 `http.Client`，以便统一控制 CookieStore、超时和禁止
重定向。测试通过 `WithHTTPTransport` 注入 `httptest.Server.Client().Transport`，
不直接替换整个 `http.Client`。

BaseURL 同时支持 `http://` 和 `https://`。生产环境推荐 HTTPS，但可信内部
系统可以直接使用 HTTP。

JSON 示例中的 `httpTimeout` 使用 `"10s"` 字符串。实际 SDK 的 Go 字段仍应使用
`time.Duration`，由示例应用或配置适配器调用 `time.ParseDuration` 转换。

### 8.2 请求、过滤和结果类型

```go
type TriggerStatus int

const (
    TriggerStatusStopped TriggerStatus = 0
    TriggerStatusRunning TriggerStatus = 1
)

type JobTriggerStatusFilter int

const (
    JobTriggerStatusFilterAll JobTriggerStatusFilter = iota
    JobTriggerStatusFilterStopped
    JobTriggerStatusFilterRunning
)

type JobFilter struct {
    JobGroup        int
    TriggerStatus   JobTriggerStatusFilter
    JobDesc         string
    ExecutorHandler string
    Author          string
}

type JobLogStatusFilter int

const (
    JobLogStatusFilterAll JobLogStatusFilter = iota
    JobLogStatusFilterSuccess
    JobLogStatusFilterFailed
    JobLogStatusFilterRunning
)

type JobLogFilter struct {
    JobGroup        int
    JobID           int
    Status          JobLogStatusFilter
    TriggerTimeFrom *time.Time
    TriggerTimeTo   *time.Time
}

type TriggerJobRequest struct {
    JobID         int
    ExecutorParam string
    AddressList   []string
}

type CancelRunningJobRequest struct {
    JobGroup int
    JobID    int
}

type DeleteJobRequest struct {
    JobGroup        int
    JobID           int
    ConfirmJobDesc  string
}

type CreateJobRequest struct {
    JobGroup               int
    JobDesc                string
    Author                 string
    AlarmEmail             string
    ScheduleType           ScheduleType
    ScheduleConf           string
    MisfireStrategy        MisfireStrategy
    ExecutorRouteStrategy  ExecutorRouteStrategy
    ExecutorHandler        string
    ExecutorParam          string
    ExecutorBlockStrategy  ExecutorBlockStrategy
    ExecutorTimeout        int
    ExecutorFailRetryCount int
    GlueType               GlueType
    GlueRemark             string
    ChildJobID             string
}

type UpdateJobRequest struct {
    ID                     int
    JobGroup               int
    JobDesc                string
    Author                 string
    AlarmEmail             string
    ScheduleType           ScheduleType
    ScheduleConf           string
    MisfireStrategy        MisfireStrategy
    ExecutorRouteStrategy  ExecutorRouteStrategy
    ExecutorHandler        string
    ExecutorParam          string
    ExecutorBlockStrategy  ExecutorBlockStrategy
    ExecutorTimeout        int
    ExecutorFailRetryCount int
    GlueType               GlueType
    GlueRemark             string
    ChildJobID             string
}
```

写请求默认值和校验：

1. 首期只允许创建和更新 `GlueType=BEAN`。
2. `JobGroup > 0`、`JobDesc`、`Author`、`ExecutorHandler` 必填。
3. `ScheduleType` 必填。
4. `ScheduleType=CRON` 时 `ScheduleConf` 必须非空。
5. `ScheduleType=FIX_RATE` 时 `ScheduleConf` 必须是大于零的秒数字符串。
6. `MisfireStrategy` 为空时使用 `DO_NOTHING`。
7. `ExecutorRouteStrategy` 为空时使用 `FIRST`。
8. `ExecutorBlockStrategy` 为空时使用 `SERIAL_EXECUTION`。
9. `ExecutorTimeout` 和 `ExecutorFailRetryCount` 默认为 `0`。
10. `TriggerJobRequest` 中的 `AddressList` 由 Client 使用逗号拼接为表单值。
11. Admin 仍会执行服务端校验，Client 只做必要的快速失败。
12. `DeleteJobRequest.JobGroup`、`JobID` 和 `ConfirmJobDesc` 必填。

`JobLogFilter.TriggerTimeFrom` 和 `TriggerTimeTo` 都为 nil 时发送空
`filterTime`；只设置一个时间应返回参数错误。

`JobFilter.TriggerStatus` 零值表示全部。传输层映射：

```text
JobTriggerStatusFilterAll     -> -1
JobTriggerStatusFilterStopped -> 0
JobTriggerStatusFilterRunning -> 1
```

查询语义：

1. `JobFilter.JobGroup=0` 表示不按分组过滤，仅管理员角色可使用。
2. 普通角色必须指定允许的 `JobGroup`。
3. `JobLogFilter.JobID>0` 时 Admin 按 JobID 查询。
4. `JobLogFilter.JobID=0` 且 `JobGroup>0` 时按分组查询。
5. `JobLogFilter.JobID=0` 且 `JobGroup=0` 时查询全部，仅管理员角色可可靠使用。

### 8.3 公开 API

```go
type Client struct {
    // contains filtered or unexported fields
}

func (c *Client) Login(ctx context.Context) error
func (c *Client) Logout(ctx context.Context) error

func (c *Client) PageJobs(ctx context.Context, page PageRequest, filter JobFilter) (Page[Job], error)
func (c *Client) GetJob(ctx context.Context, jobGroup int, jobID int) (*Job, error)
func (c *Client) CreateJob(ctx context.Context, req CreateJobRequest) (int, error)
func (c *Client) UpdateJob(ctx context.Context, req UpdateJobRequest) error
func (c *Client) DeleteJob(ctx context.Context, req DeleteJobRequest) error
func (c *Client) StartJob(ctx context.Context, jobID int) error
func (c *Client) StopJob(ctx context.Context, jobID int) error
func (c *Client) TriggerJob(ctx context.Context, req TriggerJobRequest) error
func (c *Client) NextTriggerTimes(
    ctx context.Context,
    scheduleType ScheduleType,
    conf string,
) ([]time.Time, error)

func (c *Client) PageJobLogs(ctx context.Context, page PageRequest, filter JobLogFilter) (Page[JobLog], error)
func (c *Client) GetJobLogContent(ctx context.Context, logID int64, fromLine int) (*JobLogContent, error)
func (c *Client) CancelRunningJob(ctx context.Context, req CancelRunningJobRequest) error
func (c *Client) CancelJobLog(ctx context.Context, logID int64) error
```

`DeleteJob` 进入首期，但执行前必须完成防误删校验：

1. 使用 `JobGroup + JobID` 调用 `GetJob`。
2. 比较返回 Job 的 `JobDesc` 与 `ConfirmJobDesc`。
3. 完全一致后才调用 `/jobinfo/remove`。
4. 不一致返回 `ErrConfirmationMismatch`，不得调用删除接口。
5. 删除成功后 Admin 同时删除 Job、历史调度日志和 GLUE 历史。
6. 写请求网络错误返回 `ErrOutcomeUnknown`，不得自动重试。

`UpdateJob` 使用完整可写字段。调用方需要执行：

```text
GetJob -> 修改字段 -> UpdateJob
```

Client 不实现自动部分更新，避免遗漏字段导致配置被覆盖。

`UpdateJob` 会先通过 `JobGroup + ID` 查询 Job，确认目标存在再提交更新，避免
因错误 ID 覆盖其他分组任务。

返回约定：

1. `CreateJob` 解析 `ReturnT.content` 的十进制字符串并返回 `int` JobID。
2. JobID 必须大于零；缺失或非法时返回 `ErrOutcomeUnknown`，因为 Job 可能已经创建。
3. 其他写接口只接受 `ReturnT.code=200`，否则返回 `APIError`。
4. `NextTriggerTimes` 解析 `ReturnT.content` 中的时间字符串，任何非法值返回
   `ErrInvalidResponse`。

### 8.4 分页模型

```go
type PageRequest struct {
    Start  int
    Length int
}

type Page[T any] struct {
    RecordsTotal    int `json:"recordsTotal"`
    RecordsFiltered int `json:"recordsFiltered"`
    Data            []T `json:"data"`
}
```

`Start` 对应 MyBatis `offset`，不是页码。`Length` 建议设置最大限制，避免业务
一次请求过多数据。

`PageRequest` 校验：

1. `Start >= 0`。
2. `Length > 0`。
3. `Length` 大于 `Config.MaxPageSize` 时返回参数错误，不自动截断。

### 8.5 GetJob 的限制

官方没有 `/jobinfo/loadById`。`GetJob` 必须通过分页查询查找：

```text
jobGroup = groupID
start = 0, N, 2N...
直到找到 id
```

规划要求：

1. 调用方必须提供 `jobGroup`，避免扫描全系统 Job。
2. `jobGroup > 0`、`jobID > 0`，否则返回参数错误。
3. 每页大小使用 `min(Config.MaxPageSize, 100)`。
4. 最多扫描 `Config.MaxGetJobScan` 条，默认 `10000`。
5. 超过扫描上限返回 `ErrScanLimitExceeded`。
6. 未找到时返回 `ErrJobNotFound`。
7. 文档明确这是便利方法，不是 Admin 原生接口。

## 9. 请求与错误处理

### 9.1 请求编码

管理接口统一使用：

```text
Content-Type: application/x-www-form-urlencoded; charset=UTF-8
```

所有字段使用 `url.Values` 编码，禁止手工拼接 Query String。

### 9.2 返回解析

`ReturnT<T>` 复用现有 `protocol.Return[T]`，但不要复用 Executor 的
`AccessToken` HTTP Client。

分页接口单独解码 `Page[T]`。

### 9.3 错误类型

建议定义：

```text
ErrUnauthorized
ErrLoggedOut
ErrAuthNotConfigured
ErrJobNotFound
ErrNoRunningExecution
ErrSessionExpired
ErrInvalidResponse
ErrScanLimitExceeded
ErrOutcomeUnknown
ErrUnsupportedGlueType
ErrDangerousOperation
ErrConfirmationMismatch
```

同时保留：

```go
type APIError struct {
    Operation  string
    HTTPStatus int
    Code       int
    Message    string
}
```

错误约定：

1. 登录参数错误或登录返回失败使用 `ErrUnauthorized`。
2. `Logout` 后再次调用受保护接口使用 `ErrLoggedOut`。
3. 未配置用户名或密码时使用 `ErrAuthNotConfigured`。
4. Admin 的权限错误在 3.1.1 中可能以 `ReturnT.code=500` 返回，通常无法与
   普通业务错误可靠区分，因此统一返回 `APIError`，Client 不通过消息文本猜测。
5. HTTP 403 可以包装为 `ErrUnauthorized`。
6. `ErrOutcomeUnknown` 表示写请求已经可能到达 Admin，但 Client 没有拿到可靠
   响应。调用方必须对账，不能直接重试创建或触发。
7. 写请求收到 HTTP 2xx 但响应体无法解析时返回 `ErrOutcomeUnknown`，因为服务端
   可能已经完成操作。
8. 查询请求响应体无法解析时返回 `ErrInvalidResponse`。
9. 写请求收到可解析的 `ReturnT.code != 200` 时视为明确失败，返回 `APIError`。
10. 删除确认的 `JobDesc` 不匹配时返回 `ErrConfirmationMismatch`。

### 9.4 重试策略

- 登录成功后因 Cookie 失效返回 302：重新登录并重试一次。
- 查询接口：允许一次有限网络重试。
- 创建、更新、触发、启停和取消：默认不自动重试。
- 写请求在发送阶段发生网络错误、超时或连接中断时返回 `ErrOutcomeUnknown`。
- 302 发生在权限拦截器阶段，Controller 尚未执行，因此重新登录后重试一次是安全的。
- `CreateJob` 出现 `ErrOutcomeUnknown` 后，调用方应使用
  `jobGroup + executorHandler + jobDesc` 查询 Admin 对账。
- `TriggerJob` 出现 `ErrOutcomeUnknown` 后不得自动重试，避免重复触发。
- 对 `context.Canceled`、`context.DeadlineExceeded` 不重试。
- 不跟随 HTTP 重定向。

## 10. 实现阶段

### 阶段 0：真实 Admin 契约验证

- 启动 XXL-JOB Admin 3.1.1 + MySQL 测试环境。
- 创建专用测试用户。
- 抓取登录 Cookie、分页响应、时间字段和错误响应样本。
- 确认 Spring Boot 实际 Date JSON 格式。
- 形成 `testdata/` 契约夹具。

### 阶段 1：核心 Client

- 新增 `adminclient` 骨架和 `internal/transport/form.go`。
- 实现登录、Cookie、会话恢复。
- 实现 `PageJobs`、`GetJob`、`CreateJob`、`UpdateJob`。
- 实现 `DeleteJob` 和 JobDesc 防误删校验。
- 实现 `StartJob`、`StopJob`、`TriggerJob`。
- 实现 `PageJobLogs`、`GetJobLogContent`、`CancelRunningJob`。
- 添加 mock Admin HTTP 测试。

核心 Client 只依赖部署配置中的 `jobGroupID`，不实现任何执行器分组查询或写操作。

### 阶段 2：业务集成便利 API

- 增加 Job 配置校验和默认值。
- 增加乐观并发保护：更新前检查 `updateTime` 是否变化。
- 增加“确保 Job 存在或更新”的可选帮助方法。
- 增加运行状态查询和等待执行结束的辅助方法。
- 增加 Prometheus/OpenTelemetry 扩展点。

### 阶段 3：低频和高风险能力

- 日志清理。
- GLUE 源码更新。
- 用户管理明确不纳入 SDK。

## 11. 测试规划

### 11.1 单元测试

使用 `httptest.Server` 覆盖：

1. 登录表单字段和 Cookie。
2. 302 到 `/toLogin` 后重新登录。
3. Cookie 失效后只重试一次。
4. 多个并发请求只触发一次登录。
5. 显式 `Logout` 后返回 `ErrLoggedOut`，直到再次 `Login`。
6. `ReturnT` 成功和失败。
7. 分页 JSON 解码和分页上限。
8. Create/Update/Trigger 表单编码字段完整。
9. 请求 DTO 默认值和本地校验。
10. Job 和 JobLog 过滤状态零值映射为 All，而不是 Stopped。
11. 时间字段多种格式和 `Location`。
12. `NextTriggerTimes` 无时区字符串解析。
13. `GetJob` 分页扫描、未找到和扫描上限。
14. `CancelRunningJob` 查询运行日志后调用 logKill。
15. 查询与终止之间任务已结束的竞态错误。
16. 写请求网络中断返回 `ErrOutcomeUnknown`。
17. 权限拒绝和错误映射。
18. `DeleteJob` 的 JobDesc 不匹配时拒绝删除。

### 11.2 真实 Admin 集成测试

建议使用 Docker Compose 启动：

```text
xxl-job-admin:3.1.1
mysql
```

集成测试必须覆盖：

1. 登录真实 Admin。
2. 由测试准备流程在 Admin UI 或 SQL 初始化脚本中预先创建测试执行器分组。
3. 创建 BEAN Job。
4. 更新 Job。
5. 启动和停止调度。
6. 手动触发。
7. 查询运行日志并终止。
8. 使用正确 JobDesc 确认后删除 Job。
9. JobDesc 不匹配时删除被拒绝。
10. 重启 Admin 后 Cookie 是否仍然有效。
11. 修改服务账号密码后会话失效。

阶段 3 再增加：

1. 日志清理。
2. GLUE 源码更新。

真实集成测试使用独立 build tag，例如：

```text
//go:build integration
```

普通 `go test ./...` 不依赖外部容器。

### 11.3 版本兼容测试

首期只锁定：

```text
XXL-JOB Admin 3.1.1
```

升级 Admin 版本前必须：

1. 对比 Controller 路径。
2. 对比表单字段。
3. 对比 Model JSON。
4. 对比登录 Cookie 行为。
5. 跑完整 Docker 集成测试。

## 12. 配置文件规划

新增 Admin Client 配置与 Executor 配置分离：

```json
{
  "baseURL": "https://xxl-job-admin.example.com/xxl-job-admin",
  "username": "service-account",
  "password": "replace-with-secret",
  "httpTimeout": "10s",
  "rememberLogin": false,
  "location": "Asia/Shanghai",
  "maxPageSize": 100,
  "maxGetJobScan": 10000,
  "maxResponseBodySize": 4194304
}
```

实际密码应通过环境变量覆盖：

```text
XXL_JOB_ADMIN_USERNAME
XXL_JOB_ADMIN_PASSWORD
```

配置文件建议放在业务工程：

```text
configs/xxl-job-admin.example.json
configs/xxl-job-admin.local.json
```

`xxl-job-admin.local.json` 必须加入 `.gitignore`。

配置适配器使用 `time.ParseDuration` 解析 `httpTimeout`，使用
`time.LoadLocation` 解析 `location`。容器部署必须安装 tzdata，或显式导入
`time/tzdata`。

## 13. 改动文件清单

| 操作 | 文件 | 说明 |
| --- | --- | --- |
| 新增 | `adminclient/config.go` | Admin Client 配置与校验 |
| 新增 | `adminclient/client.go` | 公共 Client 和 HTTP 编排 |
| 新增 | `adminclient/auth.go` | 登录、登出和会话恢复 |
| 新增 | `adminclient/job.go` | Job 常见操作 |
| 新增 | `adminclient/joblog.go` | 日志查询和运行终止 |
| 新增 | `adminclient/models.go` | Job、JobLog 和请求模型 |
| 新增 | `adminclient/enums.go` | Schedule、Misfire、Route、Block、Glue 枚举 |
| 新增 | `adminclient/errors.go` | API 和业务错误 |
| 新增 | `adminclient/pagination.go` | 分页模型和限制 |
| 新增 | `adminclient/time.go` | Java Date 兼容时间类型 |
| 新增 | `adminclient/*_test.go` | mock Admin 契约测试 |
| 新增 | `adminclient/integration_test.go` | 真实 Admin 3.1.1 集成测试 |
| 新增 | `internal/transport/form.go` | Cookie、表单和 302 登录检测 |
| 新增 | `examples/adminclient/main.go` | Admin Client 使用示例 |
| 新增 | `examples/adminclient/config.example.json` | 配置模板 |
| 修改 | `README.md` | 增加 Admin Client 使用说明 |
| 修改 | `.gitignore` | 忽略本地 Admin 凭据配置 |
| 修改 | `.github/workflows/ci.yml` | 增加 Admin Client 测试 |

## 14. 验收标准

1. 可以使用服务账号登录 Admin 3.1.1。
2. Cookie 失效后能自动重新登录，且最多重试一次。
3. 不依赖数据库，不绕过 Admin 权限。
4. `CreateJob` 返回真实 JobID。
5. `UpdateJob` 可完成读取、修改、写回流程。
6. `StartJob` 和 `StopJob` 语义与 Admin UI 一致。
7. `TriggerJob` 显式处理 `executorParam`。
8. `CancelRunningJob` 能通过最新运行日志终止当前执行。
9. `PageJobLogs` 可查询成功、失败和运行中日志。
10. 所有 API 支持 Context、超时和并发调用。
11. 密码、Cookie 和 Token 不出现在日志中。
12. 角色 `0` 服务账号通过预配置 JobGroup ID 完成核心 Job 操作。
13. `explicitly_logged_out` 状态不会隐式重新登录。
14. 无时区时间按 Config.Location 解析，且契约测试覆盖。
15. 写请求网络失败返回 `ErrOutcomeUnknown`，不会自动重试。
16. 首期提供 `DeleteJob`，但 JobDesc 确认不匹配时绝不调用 Admin 删除接口。
17. 不创建或修改任何业务数据库表。
18. `go test ./...`、`go vet ./...`、`go build ./...` 通过。
19. Docker 集成测试能在 Admin 3.1.1 上完成创建、更新、启停、触发和取消流程。

## 15. 风险与决策

### 15.1 主要风险

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| Admin UI API 非稳定公开契约 | 升级后接口可能变化 | 锁定 3.1.1，升级前跑契约测试 |
| 登录 Cookie 是内部实现 | Cookie 格式可能变化 | 只依赖标准 Set-Cookie，不解析内容 |
| 密码和 Cookie 属于敏感信息 | 泄露会导致 Admin 权限失守 | HTTPS、Secret、日志脱敏 |
| Update 为全量表单更新 | 部分字段遗漏会覆盖配置 | 先 Get、修改、再 Update |
| Delete 同时删历史日志 | 数据不可恢复 | 高危标记，禁止默认自动调用 |
| Delete 的确认与删除非原子 | JobDesc 在两步之间可能被其他管理员修改 | 限制并行修改、删除前即时确认并记录审计 |
| GetJob 需要分页扫描 | 大量 Job 时性能较差 | 必须提供 JobGroup，限制最大扫描量 |
| 取消操作存在查询竞态 | 日志可能已结束 | 明确返回状态并允许业务重试查询 |
| CSRF 和管理 UI 暴露风险 | Admin 管理面可被外部访问 | 网络白名单、反向代理鉴权、禁止公网暴露 |

### 15.2 已决策事项

1. Admin Client 作为独立包，不与 Executor 混合。
2. 首期只支持 XXL-JOB Admin 3.1.1。
3. 使用服务账号 Session/Cookie，不使用 `XXL-JOB-ACCESS-TOKEN`。
4. 首期支持 Job 创建、读取、更新、启停、触发、日志查询和终止运行。
5. 首期不实现用户管理、Dashboard 和 GLUE 编辑器。
6. 所有写操作默认不自动重试。
7. 真实 Admin 集成测试是发布前阻断项。
8. `DeleteJob` 进入首期，但必须执行 JobDesc 防误删确认。
9. Admin Client 不创建业务表，也不保存业务用户与 Job 的关联。
10. 核心 Job API 最小权限模式使用角色 0 服务账号和预配置 JobGroup ID。

## 16. 实施就绪结论

以下契约已经闭合，可以进入编码：

1. 首期端点、请求字段和返回模型已定义。
2. Config、PageRequest、Filter、Create/Update/Trigger 请求类型已定义。
3. 登录状态机、显式退出、会话恢复和并发单飞规则已定义。
4. 核心 Client 只使用角色 0 和外部预配置的 JobGroup ID，不包含 JobGroup 管理。
5. 时间字段、时区和 `nextTriggerTime` 解析规则已定义。
6. `GetJob` 扫描方式、页大小和上限已定义。
7. 写请求不自动重试，结果不确定使用 `ErrOutcomeUnknown`。
8. `DeleteJob` 已纳入首期，并定义 JobDesc 防误删校验。
9. Admin Client 不创建数据库表，也不做业务用户与 Job 关联。
10. mock 契约测试、真实 Admin 集成测试和验收标准已定义。

阶段 1 核心 Client、mock 契约测试和管理端示例已经完成。真实 Admin 3.1.1
集成测试已提供 `integration` build tag，发布前仍需在目标环境执行。
