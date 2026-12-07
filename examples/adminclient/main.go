package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/adminclient"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("admin client example failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := loadApplicationConfig()
	if err != nil {
		return err
	}
	if cfg.JobGroupID <= 0 {
		return fmt.Errorf("jobGroupID must be > 0")
	}

	client, err := adminclient.New(cfg.Admin, adminclient.WithLogger(logger))
	if err != nil {
		return fmt.Errorf("create admin client: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := client.Login(ctx); err != nil {
		return fmt.Errorf("login admin: %w", err)
	}
	defer func() {
		logoutCtx, logoutCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer logoutCancel()
		if err := client.Logout(logoutCtx); err != nil {
			logger.Warn("logout admin failed", slog.Any("error", err))
		}
	}()

	page, err := client.PageJobs(ctx, adminclient.PageRequest{
		Start:  0,
		Length: 10,
	}, adminclient.JobFilter{
		JobGroup:      cfg.JobGroupID,
		TriggerStatus: adminclient.JobTriggerStatusFilterAll,
	})
	if err != nil {
		return fmt.Errorf("page jobs: %w", err)
	}

	logger.Info(
		"loaded xxl-job jobs",
		slog.Int("jobGroupID", cfg.JobGroupID),
		slog.Int("total", page.RecordsTotal),
	)
	for _, job := range page.Data {
		logger.Info(
			"job",
			slog.Int("id", job.ID),
			slog.String("desc", job.JobDesc),
			slog.String("handler", job.ExecutorHandler),
			slog.Int("triggerStatus", int(job.TriggerStatus)),
		)
	}
	return nil
}
