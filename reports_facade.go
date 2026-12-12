package viya

import "context"

// ReportsService groups Visual Analytics report operations.
type ReportsService struct {
	c *Client
}

// List returns reports.
func (s *ReportsService) List(ctx context.Context, opts ListOptions) (ReportsResponse, error) {
	return s.c.GetReports(ctx, opts)
}

// Get returns report metadata and definition.
func (s *ReportsService) Get(ctx context.Context, reportID string) (ReportDefinitionResponse, error) {
	return s.c.GetReport(ctx, reportID)
}

// Image creates a report image rendering job.
func (s *ReportsService) Image(ctx context.Context, reportID string, opts ReportImageOptions) (ReportImageJob, error) {
	return s.c.GetReportImage(ctx, reportID, opts)
}
