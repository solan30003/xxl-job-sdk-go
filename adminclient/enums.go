package adminclient

// ScheduleType 是 XXL-JOB 调度类型。
type ScheduleType string

const (
	ScheduleTypeNone    ScheduleType = "NONE"
	ScheduleTypeCron    ScheduleType = "CRON"
	ScheduleTypeFixRate ScheduleType = "FIX_RATE"
)

// MisfireStrategy 是调度过期策略。
type MisfireStrategy string

const (
	MisfireStrategyDoNothing   MisfireStrategy = "DO_NOTHING"
	MisfireStrategyFireOnceNow MisfireStrategy = "FIRE_ONCE_NOW"
)

func (s MisfireStrategy) valid() bool {
	switch s {
	case MisfireStrategyDoNothing, MisfireStrategyFireOnceNow:
		return true
	default:
		return false
	}
}

// ExecutorRouteStrategy 是执行器路由策略。
type ExecutorRouteStrategy string

const (
	ExecutorRouteFirst               ExecutorRouteStrategy = "FIRST"
	ExecutorRouteLast                ExecutorRouteStrategy = "LAST"
	ExecutorRouteRound               ExecutorRouteStrategy = "ROUND"
	ExecutorRouteRandom              ExecutorRouteStrategy = "RANDOM"
	ExecutorRouteConsistentHash      ExecutorRouteStrategy = "CONSISTENT_HASH"
	ExecutorRouteLeastFrequentlyUsed ExecutorRouteStrategy = "LEAST_FREQUENTLY_USED"
	ExecutorRouteLeastRecentlyUsed   ExecutorRouteStrategy = "LEAST_RECENTLY_USED"
	ExecutorRouteFailover            ExecutorRouteStrategy = "FAILOVER"
	ExecutorRouteBusyover            ExecutorRouteStrategy = "BUSYOVER"
	ExecutorRouteShardingBroadcast   ExecutorRouteStrategy = "SHARDING_BROADCAST"
)

func (s ExecutorRouteStrategy) valid() bool {
	switch s {
	case ExecutorRouteFirst,
		ExecutorRouteLast,
		ExecutorRouteRound,
		ExecutorRouteRandom,
		ExecutorRouteConsistentHash,
		ExecutorRouteLeastFrequentlyUsed,
		ExecutorRouteLeastRecentlyUsed,
		ExecutorRouteFailover,
		ExecutorRouteBusyover,
		ExecutorRouteShardingBroadcast:
		return true
	default:
		return false
	}
}

// ExecutorBlockStrategy 是任务阻塞策略。
type ExecutorBlockStrategy string

const (
	ExecutorBlockSerialExecution ExecutorBlockStrategy = "SERIAL_EXECUTION"
	ExecutorBlockDiscardLater    ExecutorBlockStrategy = "DISCARD_LATER"
	ExecutorBlockCoverEarly      ExecutorBlockStrategy = "COVER_EARLY"
)

func (s ExecutorBlockStrategy) valid() bool {
	switch s {
	case ExecutorBlockSerialExecution, ExecutorBlockDiscardLater, ExecutorBlockCoverEarly:
		return true
	default:
		return false
	}
}

// GlueType 是 XXL-JOB 运行模式。
type GlueType string

const (
	GlueTypeBean       GlueType = "BEAN"
	GlueTypeGroovy     GlueType = "GLUE_GROOVY"
	GlueTypeShell      GlueType = "GLUE_SHELL"
	GlueTypePython     GlueType = "GLUE_PYTHON"
	GlueTypePHP        GlueType = "GLUE_PHP"
	GlueTypeNodeJS     GlueType = "GLUE_NODEJS"
	GlueTypePowerShell GlueType = "GLUE_POWERSHELL"
)

// TriggerStatus 是 Job 的调度状态。
type TriggerStatus int

const (
	TriggerStatusStopped TriggerStatus = 0
	TriggerStatusRunning TriggerStatus = 1
)

// JobTriggerStatusFilter 是 PageJobs 的零值安全过滤状态。
type JobTriggerStatusFilter int

const (
	JobTriggerStatusFilterAll JobTriggerStatusFilter = iota
	JobTriggerStatusFilterStopped
	JobTriggerStatusFilterRunning
)

// JobLogStatusFilter 是 PageJobLogs 的零值安全过滤状态。
type JobLogStatusFilter int

const (
	JobLogStatusFilterAll JobLogStatusFilter = iota
	JobLogStatusFilterSuccess
	JobLogStatusFilterFailed
	JobLogStatusFilterRunning
)
