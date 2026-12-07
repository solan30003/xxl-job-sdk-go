package adminclient

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// PageJobLogs 分页查询调度日志。
func (c *Client) PageJobLogs(
	ctx context.Context,
	page PageRequest,
	filter JobLogFilter,
) (Page[JobLog], error) {
	if err := validatePage(page, c.config.MaxPageSize); err != nil {
		return Page[JobLog]{}, err
	}
	if filter.JobGroup < 0 || filter.JobID < 0 {
		return Page[JobLog]{}, fmt.Errorf(
			"%w: JobGroup and JobID must be >= 0",
			ErrInvalidArgument,
		)
	}
	if (filter.TriggerTimeFrom == nil) != (filter.TriggerTimeTo == nil) {
		return Page[JobLog]{}, fmt.Errorf(
			"%w: TriggerTimeFrom and TriggerTimeTo must be set together",
			ErrInvalidArgument,
		)
	}
	if filter.TriggerTimeFrom != nil &&
		filter.TriggerTimeTo != nil &&
		filter.TriggerTimeFrom.After(*filter.TriggerTimeTo) {
		return Page[JobLog]{}, fmt.Errorf(
			"%w: TriggerTimeFrom must not be after TriggerTimeTo",
			ErrInvalidArgument,
		)
	}

	logStatus, err := jobLogStatusWireValue(filter.Status)
	if err != nil {
		return Page[JobLog]{}, err
	}

	filterTime := ""
	if filter.TriggerTimeFrom != nil && filter.TriggerTimeTo != nil {
		filterTime = filter.TriggerTimeFrom.In(c.config.Location).Format("2006-01-02 15:04:05") +
			" - " +
			filter.TriggerTimeTo.In(c.config.Location).Format("2006-01-02 15:04:05")
	}

	form := url.Values{
		"start":      {strconv.Itoa(page.Start)},
		"length":     {strconv.Itoa(page.Length)},
		"jobGroup":   {strconv.Itoa(filter.JobGroup)},
		"jobId":      {strconv.Itoa(filter.JobID)},
		"logStatus":  {logStatus},
		"filterTime": {filterTime},
	}

	result, err := callPage[JobLog](c, ctx, "page job logs", "/joblog/pageList", form)
	if err != nil {
		return Page[JobLog]{}, err
	}
	for i := range result.Data {
		if err := normalizeJobLogTimes(&result.Data[i], c.config.Location); err != nil {
			return Page[JobLog]{}, err
		}
	}
	return result, nil
}

// GetJobLogContent 获取 Executor 日志分页。
func (c *Client) GetJobLogContent(
	ctx context.Context,
	logID int64,
	fromLine int,
) (*JobLogContent, error) {
	if logID <= 0 || fromLine < 0 {
		return nil, fmt.Errorf("%w: logID must be > 0 and fromLine must be >= 0", ErrInvalidArgument)
	}

	result, err := callReturn[JobLogContent](
		c,
		ctx,
		"get job log content",
		"/joblog/logDetailCat",
		url.Values{
			"logId":       {strconv.FormatInt(logID, 10)},
			"fromLineNum": {strconv.Itoa(fromLine)},
		},
		requestRead,
	)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// CancelRunningJob 查询最新运行日志并终止当前执行。
func (c *Client) CancelRunningJob(ctx context.Context, req CancelRunningJobRequest) error {
	if req.JobGroup <= 0 || req.JobID <= 0 {
		return fmt.Errorf("%w: JobGroup and JobID must be > 0", ErrInvalidArgument)
	}

	page, err := c.PageJobLogs(
		ctx,
		PageRequest{Start: 0, Length: 1},
		JobLogFilter{
			JobGroup: req.JobGroup,
			JobID:    req.JobID,
			Status:   JobLogStatusFilterRunning,
		},
	)
	if err != nil {
		return err
	}
	if len(page.Data) == 0 {
		return ErrNoRunningExecution
	}
	return c.CancelJobLog(ctx, page.Data[0].ID)
}

// CancelJobLog 按调度日志 ID 终止一次执行。
func (c *Client) CancelJobLog(ctx context.Context, logID int64) error {
	if logID <= 0 {
		return fmt.Errorf("%w: logID must be > 0", ErrInvalidArgument)
	}
	_, err := callReturn[string](
		c,
		ctx,
		"cancel running job",
		"/joblog/logKill",
		url.Values{"id": {strconv.FormatInt(logID, 10)}},
		requestWrite,
	)
	return err
}

func jobLogStatusWireValue(status JobLogStatusFilter) (string, error) {
	switch status {
	case JobLogStatusFilterAll:
		return "-1", nil
	case JobLogStatusFilterSuccess:
		return "1", nil
	case JobLogStatusFilterFailed:
		return "2", nil
	case JobLogStatusFilterRunning:
		return "3", nil
	default:
		return "", fmt.Errorf("%w: unsupported log status filter %d", ErrInvalidArgument, status)
	}
}
