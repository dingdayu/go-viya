package viya

import "context"

// ModelsService groups model management operations.
type ModelsService struct {
	c *Client

	Projects   *ModelProjectsService
	Registered *RegisteredModelsService
	Modules    *MASModulesService
}

func newModelsService(client *Client) *ModelsService {
	service := &ModelsService{c: client}
	service.Projects = &ModelProjectsService{c: client}
	service.Registered = &RegisteredModelsService{c: client}
	service.Modules = &MASModulesService{c: client}
	return service
}

// ModelProjectsService groups AutoML project operations.
type ModelProjectsService struct {
	c *Client
}

// List returns AutoML projects.
func (s *ModelProjectsService) List(ctx context.Context, opts ListOptions) (MLProjectsResponse, error) {
	return s.c.GetMLProjects(ctx, opts)
}

// Get returns one AutoML project.
func (s *ModelProjectsService) Get(ctx context.Context, projectID string) (MLProject, error) {
	return s.c.GetMLProject(ctx, projectID)
}

// Create creates an AutoML project.
func (s *ModelProjectsService) Create(ctx context.Context, req CreateMLProjectRequest) (MLProject, error) {
	return s.c.CreateMLProject(ctx, req)
}

// Run runs pipeline automation for an AutoML project.
func (s *ModelProjectsService) Run(ctx context.Context, projectID string) (MLProject, error) {
	return s.c.RunMLProject(ctx, projectID)
}

// RegisteredModelsService groups model repository operations.
type RegisteredModelsService struct {
	c *Client
}

// List returns registered models.
func (s *RegisteredModelsService) List(ctx context.Context, opts ListOptions) (RegisteredModelsResponse, error) {
	return s.c.GetRegisteredModels(ctx, opts)
}

// MASModulesService groups MAS module operations.
type MASModulesService struct {
	c *Client
}

// List returns published MAS modules.
func (s *MASModulesService) List(ctx context.Context, opts ListOptions) (ModelsAndDecisionsResponse, error) {
	return s.c.GetModelsAndDecisions(ctx, opts)
}

// Score scores data through a MAS module step.
func (s *MASModulesService) Score(ctx context.Context, moduleID string, stepID string, req ScoreDataRequest) (map[string]any, error) {
	return s.c.ScoreData(ctx, moduleID, stepID, req)
}
