package adminclient

import (
	"encoding/json"
	"time"
)

// Job 是 XXL-JOB Job 配置读取模型。
type Job struct {
	ID                     int                   `json:"id"`
	JobGroup               int                   `json:"jobGroup"`
	JobDesc                string                `json:"jobDesc"`
	AddTime                FlexibleTime          `json:"addTime"`
	UpdateTime             FlexibleTime          `json:"updateTime"`
	Author                 string                `json:"author"`
	AlarmEmail             string                `json:"alarmEmail"`
	ScheduleType           ScheduleType          `json:"scheduleType"`
	ScheduleConf           string                `json:"scheduleConf"`
	MisfireStrategy        MisfireStrategy       `json:"misfireStrategy"`
	ExecutorRouteStrategy  ExecutorRouteStrategy `json:"executorRouteStrategy"`
	ExecutorHandler        string                `json:"executorHandler"`
	ExecutorParam          string                `json:"executorParam"`
	ExecutorBlockStrategy  ExecutorBlockStrategy `json:"executorBlockStrategy"`
	ExecutorTimeout        int                   `json:"executorTimeout"`
	ExecutorFailRetryCount int                   `json:"executorFailRetryCount"`
	GlueType               GlueType              `json:"glueType"`
	GlueSource             string                `json:"glueSource"`
	GlueRemark             string                `json:"glueRemark"`
	GlueUpdateTime         FlexibleTime          `json:"glueUpdatetime"`
	ChildJobID             string                `json:"childJobId"`
	TriggerStatus          TriggerStatus         `json:"triggerStatus"`
	TriggerLastTime        int64                 `json:"triggerLastTime"`
	TriggerNextTime        int64                 `json:"triggerNextTime"`
}

// JobLog 是 XXL-JOB 调度日志读取模型。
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

// JobLogContent 是 Admin /joblog/logDetailCat 返回的日志分页。
//
// Admin UI 使用 Spring Jackson 将 boolean isEnd 序列化为 end；部分代理或
// 兼容实现可能返回 isEnd，因此同时兼容两者。
type JobLogContent struct {
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	LogContent  string `json:"logContent"`
	IsEnd       bool   `json:"end"`
}

// UnmarshalJSON 兼容 end 和 isEnd 两种结束标记字段。
func (c *JobLogContent) UnmarshalJSON(data []byte) error {
	var value struct {
		FromLineNum int    `json:"fromLineNum"`
		ToLineNum   int    `json:"toLineNum"`
		LogContent  string `json:"logContent"`
		End         *bool  `json:"end"`
		IsEnd       *bool  `json:"isEnd"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	c.FromLineNum = value.FromLineNum
	c.ToLineNum = value.ToLineNum
	c.LogContent = value.LogContent
	c.IsEnd = (value.End != nil && *value.End) || (value.IsEnd != nil && *value.IsEnd)
	return nil
}

// MarshalJSON 始终输出 Admin UI 使用的 end 字段。
func (c JobLogContent) MarshalJSON() ([]byte, error) {
	type output struct {
		FromLineNum int    `json:"fromLineNum"`
		ToLineNum   int    `json:"toLineNum"`
		LogContent  string `json:"logContent"`
		End         bool   `json:"end"`
	}
	return json.Marshal(output{
		FromLineNum: c.FromLineNum,
		ToLineNum:   c.ToLineNum,
		LogContent:  c.LogContent,
		End:         c.IsEnd,
	})
}

// JobFilter 是 PageJobs 过滤条件。
type JobFilter struct {
	JobGroup        int
	TriggerStatus   JobTriggerStatusFilter
	JobDesc         string
	ExecutorHandler string
	Author          string
}

// JobLogFilter 是 PageJobLogs 过滤条件。
type JobLogFilter struct {
	JobGroup        int
	JobID           int
	Status          JobLogStatusFilter
	TriggerTimeFrom *time.Time
	TriggerTimeTo   *time.Time
}

// TriggerJobRequest 是手动触发参数。
type TriggerJobRequest struct {
	JobID         int
	ExecutorParam string
	AddressList   []string
}

// CancelRunningJobRequest 指定 Job 所属分组和 JobID。
type CancelRunningJobRequest struct {
	JobGroup int
	JobID    int
}

// DeleteJobRequest 要求调用方明确确认 JobDesc，避免误删。
type DeleteJobRequest struct {
	JobGroup       int
	JobID          int
	ConfirmJobDesc string
}

// CreateJobRequest 是创建 BEAN Job 的请求。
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

// UpdateJobRequest 是完整可写字段更新请求。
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

func normalizeJobTimes(job *Job, location *time.Location) error {
	times := []*FlexibleTime{
		&job.AddTime,
		&job.UpdateTime,
		&job.GlueUpdateTime,
	}
	for _, value := range times {
		if err := value.normalize(location); err != nil {
			return err
		}
	}
	return nil
}

func normalizeJobLogTimes(jobLog *JobLog, location *time.Location) error {
	times := []*FlexibleTime{
		&jobLog.TriggerTime,
		&jobLog.HandleTime,
	}
	for _, value := range times {
		if err := value.normalize(location); err != nil {
			return err
		}
	}
	return nil
}
