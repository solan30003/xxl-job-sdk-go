package protocol

// Return 是 XXL-JOB HTTP API 的通用响应包装。
type Return[T any] struct {
	Code    int    `json:"code"`              // 200 表示正常，其他值表示失败
	Msg     string `json:"msg,omitempty"`     // 失败时的提示信息
	Content T      `json:"content,omitempty"` // 业务响应内容
}

// RegistryParam 是 Executor 向 Admin 注册和注销时提交的参数。
type RegistryParam struct {
	RegistryGroup string `json:"registryGroup"`
	RegistryKey   string `json:"registryKey"`
	RegistryValue string `json:"registryValue"`
}

// CallbackParamList 是任务完成后提交给 Admin 的回调参数列表。
//
// XXL-JOB 使用切片承载一次请求，虽然当前 Executor 每次只回调一个任务，
// 保留切片形式可以与 Admin 侧协议保持一致。
type CallbackParamList []HandleCallbackParam

// HandleCallbackParam 描述一次任务执行结果。
type HandleCallbackParam struct {
	LogID       int64  `json:"logId"`
	LogDateTime int64  `json:"logDateTim"`
	HandleCode  int    `json:"handleCode"`
	HandleMsg   string `json:"handleMsg,omitempty"`
}

// TriggerParam 是 Admin 触发任务时提交给 Executor 的完整参数。
type TriggerParam struct {
	JobID                 int64  `json:"jobId"`
	ExecutorHandler       string `json:"executorHandler"`
	ExecutorParams        string `json:"executorParams"`
	ExecutorBlockStrategy string `json:"executorBlockStrategy"`
	ExecutorTimeout       int64  `json:"executorTimeout"`
	LogID                 int64  `json:"logId"`
	LogDateTime           int64  `json:"logDateTime"`
	GlueType              string `json:"glueType"`
	GlueSource            string `json:"glueSource"`
	GlueUpdatetime        int64  `json:"glueUpdatetime"`
	BroadcastIndex        int64  `json:"broadcastIndex"`
	BroadcastTotal        int64  `json:"broadcastTotal"`
}

// KillParam 是 Admin 终止任务时提交的参数。
//
// XXL-JOB 3.1.1 只传递 JobID，不传递 LogID。Executor 需要在同一
// JobID 可能对应多个排队或覆盖任务时自行确定取消范围。
type KillParam struct {
	JobID int64 `json:"jobId"`
}

// IdleBeatParam 是 Admin 查询某个 JobID 是否空闲时提交的参数。
type IdleBeatParam struct {
	JobID int64 `json:"jobId"`
}

// LogParam 是 Admin 查询任务日志时提交的参数。
type LogParam struct {
	LogDateTime int64 `json:"logDateTim"`
	LogID       int64 `json:"logId"`
	FromLineNum int   `json:"fromLineNum"`
}

// LogResult 是返回给 Admin 的分页日志内容。
type LogResult struct {
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	LogContent  string `json:"logContent"`
	IsEnd       bool   `json:"isEnd"`
}

// NewCallback 从触发参数构造任务执行结果。
func NewCallback(param TriggerParam, code int, msg string) HandleCallbackParam {
	return HandleCallbackParam{
		LogID:       param.LogID,
		LogDateTime: param.LogDateTime,
		HandleCode:  code,
		HandleMsg:   msg,
	}
}
