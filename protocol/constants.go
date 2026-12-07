package protocol

// XXL-JOB 协议中的通用响应码。
const (
	// SuccessCode 表示业务调用成功。
	SuccessCode = 200
	// FailureCode 表示业务调用失败。
	FailureCode = 500
)

// AccessTokenHeader 是 XXL-JOB Admin 和 Executor 双向通信使用的鉴权头。
const AccessTokenHeader = "XXL-JOB-ACCESS-TOKEN"

// RegistryGroup 是 XXL-JOB 执行器注册时使用的固定分组名称。
const RegistryGroup = "EXECUTOR"

// BlockStrategy 表示同一 JobID 已有任务运行时，新触发任务的处理策略。
type BlockStrategy string

const (
	// SerialExecution 将后续任务放入同一 JobID 的串行队列。
	SerialExecution BlockStrategy = "SERIAL_EXECUTION"
	// DiscardLater 在已有任务运行时直接丢弃后续任务。
	DiscardLater BlockStrategy = "DISCARD_LATER"
	// CoverEarly 取消正在执行的任务并立即执行新任务。
	CoverEarly BlockStrategy = "COVER_EARLY"
)

// Valid 判断阻塞策略是否为当前支持的 XXL-JOB 3.x 协议值。
func (s BlockStrategy) Valid() bool {
	switch s {
	case SerialExecution, DiscardLater, CoverEarly:
		return true
	default:
		return false
	}
}
