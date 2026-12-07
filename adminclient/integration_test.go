//go:build integration

package adminclient

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestAdminClientIntegration(t *testing.T) {
	baseURL := os.Getenv("XXL_JOB_ADMIN_URL")
	username := os.Getenv("XXL_JOB_ADMIN_USERNAME")
	password := os.Getenv("XXL_JOB_ADMIN_PASSWORD")
	jobGroupValue := os.Getenv("XXL_JOB_ADMIN_JOB_GROUP_ID")
	if baseURL == "" || username == "" || password == "" || jobGroupValue == "" {
		t.Skip("set XXL_JOB_ADMIN_URL, XXL_JOB_ADMIN_USERNAME, XXL_JOB_ADMIN_PASSWORD and XXL_JOB_ADMIN_JOB_GROUP_ID")
	}

	jobGroupID, err := strconv.Atoi(jobGroupValue)
	if err != nil || jobGroupID <= 0 {
		t.Fatalf("invalid XXL_JOB_ADMIN_JOB_GROUP_ID: %q", jobGroupValue)
	}

	location := time.Local
	if locationName := os.Getenv("XXL_JOB_ADMIN_TIMEZONE"); locationName != "" {
		location, err = time.LoadLocation(locationName)
		if err != nil {
			t.Fatalf("load XXL_JOB_ADMIN_TIMEZONE: %v", err)
		}
	}

	client, err := New(Config{
		BaseURL:  baseURL,
		Username: username,
		Password: password,
		Location: location,
	})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := client.Login(ctx); err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	t.Cleanup(func() {
		logoutCtx, logoutCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer logoutCancel()
		_ = client.Logout(logoutCtx)
	})

	jobDesc := fmt.Sprintf("go-adminclient-integration-%d", time.Now().UnixNano())
	jobID, err := client.CreateJob(ctx, CreateJobRequest{
		JobGroup:        jobGroupID,
		JobDesc:         jobDesc,
		Author:          "go-adminclient-integration",
		ScheduleType:    ScheduleTypeFixRate,
		ScheduleConf:    "300",
		ExecutorHandler: "integration.noop",
		MisfireStrategy: MisfireStrategyDoNothing,
	})
	if err != nil {
		t.Fatalf("CreateJob returned error: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		err := client.DeleteJob(cleanupCtx, DeleteJobRequest{
			JobGroup:       jobGroupID,
			JobID:          jobID,
			ConfirmJobDesc: jobDesc,
		})
		if err != nil && !errors.Is(err, ErrJobNotFound) {
			t.Errorf("cleanup DeleteJob returned error: %v", err)
		}
	})

	job, err := client.GetJob(ctx, jobGroupID, jobID)
	if err != nil {
		t.Fatalf("GetJob returned error: %v", err)
	}
	if job.JobDesc != jobDesc {
		t.Fatalf("JobDesc = %q, want %q", job.JobDesc, jobDesc)
	}

	if err := client.UpdateJob(ctx, UpdateJobRequest{
		ID:                     job.ID,
		JobGroup:               job.JobGroup,
		JobDesc:                job.JobDesc,
		Author:                 job.Author,
		AlarmEmail:             job.AlarmEmail,
		ScheduleType:           job.ScheduleType,
		ScheduleConf:           job.ScheduleConf,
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
		t.Fatalf("UpdateJob returned error: %v", err)
	}

	times, err := client.NextTriggerTimes(ctx, ScheduleTypeFixRate, "300")
	if err != nil {
		t.Fatalf("NextTriggerTimes returned error: %v", err)
	}
	if len(times) == 0 {
		t.Fatal("NextTriggerTimes returned no values")
	}

	if err := client.StartJob(ctx, jobID); err != nil {
		t.Fatalf("StartJob returned error: %v", err)
	}
	if err := client.StopJob(ctx, jobID); err != nil {
		t.Fatalf("StopJob returned error: %v", err)
	}
	if err := client.TriggerJob(ctx, TriggerJobRequest{
		JobID:         jobID,
		ExecutorParam: `{"source":"integration"}`,
	}); err != nil {
		t.Fatalf("TriggerJob returned error: %v", err)
	}

	_, err = client.PageJobLogs(ctx, PageRequest{Start: 0, Length: 10}, JobLogFilter{
		JobGroup: jobGroupID,
		JobID:    jobID,
		Status:   JobLogStatusFilterAll,
	})
	if err != nil {
		t.Fatalf("PageJobLogs returned error: %v", err)
	}

	if err := client.StopJob(ctx, jobID); err != nil {
		t.Fatalf("second StopJob returned error: %v", err)
	}
}
