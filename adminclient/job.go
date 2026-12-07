package adminclient

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PageJobs 分页查询 Job。
func (c *Client) PageJobs(
	ctx context.Context,
	page PageRequest,
	filter JobFilter,
) (Page[Job], error) {
	if err := validatePage(page, c.config.MaxPageSize); err != nil {
		return Page[Job]{}, err
	}
	if filter.JobGroup < 0 {
		return Page[Job]{}, fmt.Errorf("%w: JobGroup must be >= 0", ErrInvalidArgument)
	}

	triggerStatus, err := jobTriggerStatusWireValue(filter.TriggerStatus)
	if err != nil {
		return Page[Job]{}, err
	}

	form := url.Values{
		"start":           {strconv.Itoa(page.Start)},
		"length":          {strconv.Itoa(page.Length)},
		"jobGroup":        {strconv.Itoa(filter.JobGroup)},
		"triggerStatus":   {triggerStatus},
		"jobDesc":         {filter.JobDesc},
		"executorHandler": {filter.ExecutorHandler},
		"author":          {filter.Author},
	}

	result, err := callPage[Job](c, ctx, "page jobs", "/jobinfo/pageList", form)
	if err != nil {
		return Page[Job]{}, err
	}
	for i := range result.Data {
		if err := normalizeJobTimes(&result.Data[i], c.config.Location); err != nil {
			return Page[Job]{}, err
		}
	}
	return result, nil
}

// GetJob 在指定 JobGroup 内分页查找 Job。
func (c *Client) GetJob(ctx context.Context, jobGroup int, jobID int) (*Job, error) {
	if jobGroup <= 0 || jobID <= 0 {
		return nil, fmt.Errorf("%w: jobGroup and jobID must be > 0", ErrInvalidArgument)
	}

	pageSize := c.config.MaxPageSize
	if pageSize > 100 {
		pageSize = 100
	}

	start := 0
	scanned := 0
	for {
		if scanned >= c.config.MaxGetJobScan {
			return nil, ErrScanLimitExceeded
		}

		length := pageSize
		if remaining := c.config.MaxGetJobScan - scanned; remaining < length {
			length = remaining
		}
		if length <= 0 {
			return nil, ErrScanLimitExceeded
		}

		page, err := c.PageJobs(ctx, PageRequest{Start: start, Length: length}, JobFilter{
			JobGroup:      jobGroup,
			TriggerStatus: JobTriggerStatusFilterAll,
		})
		if err != nil {
			return nil, err
		}
		if len(page.Data) == 0 {
			break
		}

		for i := range page.Data {
			if page.Data[i].ID == jobID {
				if page.Data[i].JobGroup != 0 && page.Data[i].JobGroup != jobGroup {
					return nil, fmt.Errorf(
						"%w: job %d belongs to group %d, want %d",
						ErrInvalidResponse,
						jobID,
						page.Data[i].JobGroup,
						jobGroup,
					)
				}
				job := page.Data[i]
				return &job, nil
			}
		}

		scanned += len(page.Data)
		start += len(page.Data)
		if start >= page.RecordsTotal {
			break
		}
	}
	return nil, ErrJobNotFound
}

// CreateJob 创建 BEAN Job，并返回 Admin 生成的 JobID。
func (c *Client) CreateJob(ctx context.Context, req CreateJobRequest) (int, error) {
	if err := normalizeCreateJobRequest(&req); err != nil {
		return 0, err
	}

	content, err := callReturn[string](
		c,
		ctx,
		"create job",
		"/jobinfo/add",
		createJobForm(req),
		requestWrite,
	)
	if err != nil {
		return 0, err
	}

	jobID, err := strconv.Atoi(strings.TrimSpace(content))
	if err != nil || jobID <= 0 {
		return 0, fmt.Errorf(
			"%w: create job returned invalid id %q",
			ErrOutcomeUnknown,
			content,
		)
	}
	return jobID, nil
}

// UpdateJob 全量更新 Job 可写字段。
func (c *Client) UpdateJob(ctx context.Context, req UpdateJobRequest) error {
	if err := normalizeUpdateJobRequest(&req); err != nil {
		return err
	}
	current, err := c.GetJob(ctx, req.JobGroup, req.ID)
	if err != nil {
		return err
	}
	if current.GlueType != "" && current.GlueType != GlueTypeBean {
		return fmt.Errorf("%w: existing GlueType=%s", ErrUnsupportedGlueType, current.GlueType)
	}
	_, err = callReturn[string](
		c,
		ctx,
		"update job",
		"/jobinfo/update",
		updateJobForm(req),
		requestWrite,
	)
	return err
}

// DeleteJob 在确认 JobDesc 后删除 Job。
//
// Admin 会同时删除 Job、历史调度日志和 GLUE 历史。
func (c *Client) DeleteJob(ctx context.Context, req DeleteJobRequest) error {
	if req.JobGroup <= 0 || req.JobID <= 0 || req.ConfirmJobDesc == "" {
		return fmt.Errorf(
			"%w: JobGroup, JobID and ConfirmJobDesc are required",
			ErrInvalidArgument,
		)
	}

	job, err := c.GetJob(ctx, req.JobGroup, req.JobID)
	if err != nil {
		return err
	}
	if job.JobDesc != req.ConfirmJobDesc {
		return fmt.Errorf(
			"%w: current jobDesc=%q confirmJobDesc=%q",
			ErrConfirmationMismatch,
			job.JobDesc,
			req.ConfirmJobDesc,
		)
	}

	_, err = callReturn[string](
		c,
		ctx,
		"delete job",
		"/jobinfo/remove",
		url.Values{"id": {strconv.Itoa(req.JobID)}},
		requestWrite,
	)
	return err
}

// StartJob 启动 Job 调度。
func (c *Client) StartJob(ctx context.Context, jobID int) error {
	return c.jobIDAction(ctx, "start job", "/jobinfo/start", jobID)
}

// StopJob 停止后续自动调度，不终止当前运行。
func (c *Client) StopJob(ctx context.Context, jobID int) error {
	return c.jobIDAction(ctx, "stop job", "/jobinfo/stop", jobID)
}

func (c *Client) jobIDAction(
	ctx context.Context,
	operation string,
	action string,
	jobID int,
) error {
	if jobID <= 0 {
		return fmt.Errorf("%w: jobID must be > 0", ErrInvalidArgument)
	}
	_, err := callReturn[string](
		c,
		ctx,
		operation,
		action,
		url.Values{"id": {strconv.Itoa(jobID)}},
		requestWrite,
	)
	return err
}

// TriggerJob 手动触发一次 Job。
func (c *Client) TriggerJob(ctx context.Context, req TriggerJobRequest) error {
	if req.JobID <= 0 {
		return fmt.Errorf("%w: JobID must be > 0", ErrInvalidArgument)
	}
	_, err := callReturn[string](
		c,
		ctx,
		"trigger job",
		"/jobinfo/trigger",
		url.Values{
			"id":            {strconv.Itoa(req.JobID)},
			"executorParam": {req.ExecutorParam},
			"addressList":   {strings.Join(req.AddressList, ",")},
		},
		requestWrite,
	)
	return err
}

// NextTriggerTimes 返回最多 5 个预计触发时间。
func (c *Client) NextTriggerTimes(
	ctx context.Context,
	scheduleType ScheduleType,
	conf string,
) ([]time.Time, error) {
	if err := validateSchedule(scheduleType, conf); err != nil {
		return nil, err
	}

	values, err := callReturn[[]string](
		c,
		ctx,
		"next trigger time",
		"/jobinfo/nextTriggerTime",
		url.Values{
			"scheduleType": {string(scheduleType)},
			"scheduleConf": {conf},
		},
		requestRead,
	)
	if err != nil {
		return nil, err
	}

	result := make([]time.Time, 0, len(values))
	for _, value := range values {
		parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, c.config.Location)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid next trigger time %q", ErrInvalidResponse, value)
		}
		result = append(result, parsed)
	}
	return result, nil
}

func jobTriggerStatusWireValue(status JobTriggerStatusFilter) (string, error) {
	switch status {
	case JobTriggerStatusFilterAll:
		return "-1", nil
	case JobTriggerStatusFilterStopped:
		return "0", nil
	case JobTriggerStatusFilterRunning:
		return "1", nil
	default:
		return "", fmt.Errorf("%w: unsupported trigger status filter %d", ErrInvalidArgument, status)
	}
}

func normalizeCreateJobRequest(req *CreateJobRequest) error {
	if req.JobGroup <= 0 {
		return fmt.Errorf("%w: JobGroup must be > 0", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.JobDesc) == "" {
		return fmt.Errorf("%w: JobDesc is required", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.Author) == "" {
		return fmt.Errorf("%w: Author is required", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.ExecutorHandler) == "" {
		return fmt.Errorf("%w: ExecutorHandler is required", ErrInvalidArgument)
	}
	if req.GlueType == "" {
		req.GlueType = GlueTypeBean
	}
	if req.GlueType != GlueTypeBean {
		return fmt.Errorf("%w: GlueType=%s", ErrUnsupportedGlueType, req.GlueType)
	}
	if err := validateSchedule(req.ScheduleType, req.ScheduleConf); err != nil {
		return err
	}
	if req.MisfireStrategy == "" {
		req.MisfireStrategy = MisfireStrategyDoNothing
	}
	if !req.MisfireStrategy.valid() {
		return fmt.Errorf("%w: unsupported MisfireStrategy %s", ErrInvalidArgument, req.MisfireStrategy)
	}
	if req.ExecutorRouteStrategy == "" {
		req.ExecutorRouteStrategy = ExecutorRouteFirst
	}
	if !req.ExecutorRouteStrategy.valid() {
		return fmt.Errorf(
			"%w: unsupported ExecutorRouteStrategy %s",
			ErrInvalidArgument,
			req.ExecutorRouteStrategy,
		)
	}
	if req.ExecutorBlockStrategy == "" {
		req.ExecutorBlockStrategy = ExecutorBlockSerialExecution
	}
	if !req.ExecutorBlockStrategy.valid() {
		return fmt.Errorf(
			"%w: unsupported ExecutorBlockStrategy %s",
			ErrInvalidArgument,
			req.ExecutorBlockStrategy,
		)
	}
	if req.ExecutorTimeout < 0 || req.ExecutorFailRetryCount < 0 {
		return fmt.Errorf(
			"%w: ExecutorTimeout and ExecutorFailRetryCount must be >= 0",
			ErrInvalidArgument,
		)
	}
	return nil
}

func normalizeUpdateJobRequest(req *UpdateJobRequest) error {
	if req.ID <= 0 {
		return fmt.Errorf("%w: ID must be > 0", ErrInvalidArgument)
	}
	create := CreateJobRequest{
		JobGroup:               req.JobGroup,
		JobDesc:                req.JobDesc,
		Author:                 req.Author,
		AlarmEmail:             req.AlarmEmail,
		ScheduleType:           req.ScheduleType,
		ScheduleConf:           req.ScheduleConf,
		MisfireStrategy:        req.MisfireStrategy,
		ExecutorRouteStrategy:  req.ExecutorRouteStrategy,
		ExecutorHandler:        req.ExecutorHandler,
		ExecutorParam:          req.ExecutorParam,
		ExecutorBlockStrategy:  req.ExecutorBlockStrategy,
		ExecutorTimeout:        req.ExecutorTimeout,
		ExecutorFailRetryCount: req.ExecutorFailRetryCount,
		GlueType:               req.GlueType,
		GlueRemark:             req.GlueRemark,
		ChildJobID:             req.ChildJobID,
	}
	if err := normalizeCreateJobRequest(&create); err != nil {
		return err
	}
	req.MisfireStrategy = create.MisfireStrategy
	req.ExecutorRouteStrategy = create.ExecutorRouteStrategy
	req.ExecutorBlockStrategy = create.ExecutorBlockStrategy
	req.GlueType = create.GlueType
	return nil
}

func validateSchedule(scheduleType ScheduleType, conf string) error {
	switch scheduleType {
	case ScheduleTypeNone:
		return nil
	case ScheduleTypeCron:
		if strings.TrimSpace(conf) == "" {
			return fmt.Errorf("%w: CRON scheduleConf is required", ErrInvalidArgument)
		}
		return nil
	case ScheduleTypeFixRate:
		seconds, err := strconv.Atoi(strings.TrimSpace(conf))
		if err != nil || seconds <= 0 {
			return fmt.Errorf("%w: FIX_RATE scheduleConf must be > 0", ErrInvalidArgument)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported ScheduleType %s", ErrInvalidArgument, scheduleType)
	}
}

func createJobForm(req CreateJobRequest) url.Values {
	return jobWriteForm(
		"",
		req.JobGroup,
		req.JobDesc,
		req.Author,
		req.AlarmEmail,
		req.ScheduleType,
		req.ScheduleConf,
		req.MisfireStrategy,
		req.ExecutorRouteStrategy,
		req.ExecutorHandler,
		req.ExecutorParam,
		req.ExecutorBlockStrategy,
		req.ExecutorTimeout,
		req.ExecutorFailRetryCount,
		req.GlueType,
		req.GlueRemark,
		req.ChildJobID,
	)
}

func updateJobForm(req UpdateJobRequest) url.Values {
	return jobWriteForm(
		strconv.Itoa(req.ID),
		req.JobGroup,
		req.JobDesc,
		req.Author,
		req.AlarmEmail,
		req.ScheduleType,
		req.ScheduleConf,
		req.MisfireStrategy,
		req.ExecutorRouteStrategy,
		req.ExecutorHandler,
		req.ExecutorParam,
		req.ExecutorBlockStrategy,
		req.ExecutorTimeout,
		req.ExecutorFailRetryCount,
		req.GlueType,
		req.GlueRemark,
		req.ChildJobID,
	)
}

func jobWriteForm(
	id string,
	jobGroup int,
	jobDesc string,
	author string,
	alarmEmail string,
	scheduleType ScheduleType,
	scheduleConf string,
	misfireStrategy MisfireStrategy,
	executorRouteStrategy ExecutorRouteStrategy,
	executorHandler string,
	executorParam string,
	executorBlockStrategy ExecutorBlockStrategy,
	executorTimeout int,
	executorFailRetryCount int,
	glueType GlueType,
	glueRemark string,
	childJobID string,
) url.Values {
	form := url.Values{
		"jobGroup":               {strconv.Itoa(jobGroup)},
		"jobDesc":                {jobDesc},
		"author":                 {author},
		"alarmEmail":             {alarmEmail},
		"scheduleType":           {string(scheduleType)},
		"scheduleConf":           {scheduleConf},
		"misfireStrategy":        {string(misfireStrategy)},
		"executorRouteStrategy":  {string(executorRouteStrategy)},
		"executorHandler":        {executorHandler},
		"executorParam":          {executorParam},
		"executorBlockStrategy":  {string(executorBlockStrategy)},
		"executorTimeout":        {strconv.Itoa(executorTimeout)},
		"executorFailRetryCount": {strconv.Itoa(executorFailRetryCount)},
		"glueType":               {string(glueType)},
		"glueRemark":             {glueRemark},
		"childJobId":             {childJobID},
	}
	if id != "" {
		form.Set("id", id)
	}
	return form
}
