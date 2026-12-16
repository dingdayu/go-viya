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

// SubmitWithReceipt submits SAS code and returns a typed receipt.
func (s *JobExecutionService) SubmitWithReceipt(ctx context.Context, req SubmitJobExecutionCodeRequest) (JobExecutionSubmitReceipt, error) {
	return s.c.SubmitJobExecutionCodeWithReceipt(ctx, req)
}

// SubmitRequest submits a persisted Job Execution request.
func (s *JobExecutionService) SubmitRequest(ctx context.Context, jobRequestID string) (JobExecutionJob, error) {
	return s.c.SubmitJobExecutionRequest(ctx, jobRequestID)
}

// SubmitRequestWithReceipt submits a persisted Job Execution request and returns a typed receipt.
func (s *JobExecutionService) SubmitRequestWithReceipt(ctx context.Context, jobRequestID string) (JobExecutionSubmitReceipt, error) {
	return s.c.SubmitJobExecutionRequestWithReceipt(ctx, jobRequestID)
}

// Cancel cancels a Job Execution job.
func (s *JobExecutionService) Cancel(ctx context.Context, jobID string) error {
	return s.c.CancelJobExecutionJob(ctx, jobID)
}

// Log returns the log for a Job Execution job when available.
func (s *JobExecutionService) Log(ctx context.Context, jobID string) (string, error) {
	return s.c.GetJobExecutionJobLog(ctx, jobID)
}

// LogInfo returns bounded log metadata and content for a job.
func (s *JobExecutionService) LogInfo(ctx context.Context, jobID string) (JobExecutionLogInfo, error) {
	return s.c.GetJobExecutionJobLogInfo(ctx, jobID)
}

// LogBounded returns log metadata and content read with a local byte limit.
func (s *JobExecutionService) LogBounded(ctx context.Context, jobID string, maxBytes int64) (JobExecutionLogInfo, error) {
	return s.c.GetJobExecutionJobLogInfoBounded(ctx, jobID, maxBytes)
}
