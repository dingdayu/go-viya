package viya

import "context"

// JobExecutionService groups Job Execution API operations.
type JobExecutionService struct {
	c *Client
}

// List returns Job Execution jobs.
func (s *JobExecutionService) List(ctx context.Context, opts ListOptions) (JobExecutionJobsResponse, error) {
	return s.c.GetJobExecutionJobs(ctx, opts)
}

// Get returns one Job Execution job.
func (s *JobExecutionService) Get(ctx context.Context, jobID string) (JobExecutionJob, error) {
	return s.c.GetJobExecutionJob(ctx, jobID)
}

// Submit submits SAS code as a Job Execution job.
func (s *JobExecutionService) Submit(ctx context.Context, req SubmitJobExecutionCodeRequest) (JobExecutionJob, error) {
	return s.c.SubmitJobExecutionCode(ctx, req)
}

// Cancel cancels a Job Execution job.
func (s *JobExecutionService) Cancel(ctx context.Context, jobID string) error {
	return s.c.CancelJobExecutionJob(ctx, jobID)
}

// Log returns the log for a Job Execution job when available.
func (s *JobExecutionService) Log(ctx context.Context, jobID string) (string, error) {
	return s.c.GetJobExecutionJobLog(ctx, jobID)
}
