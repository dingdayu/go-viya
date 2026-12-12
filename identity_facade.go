package viya

import "context"

// IdentityService groups Identities API operations.
type IdentityService struct {
	c *Client

	Users  *IdentityUsersService
	Groups *IdentityGroupsService
	LDAP   *IdentityLDAPService
}

func newIdentityService(client *Client) *IdentityService {
	service := &IdentityService{c: client}
	service.Users = &IdentityUsersService{c: client}
	service.Groups = &IdentityGroupsService{c: client}
	service.LDAP = &IdentityLDAPService{c: client}
	return service
}

// IdentityUsersService groups identity user operations.
type IdentityUsersService struct {
	c *Client
}

// List returns identity users.
func (s *IdentityUsersService) List(ctx context.Context, opts ...ListOptions) (IdentityUsersResponse, error) {
	return s.c.GetIdentitiesUsers(ctx, opts...)
}

// IdentityGroupsService groups identity group operations.
type IdentityGroupsService struct {
	c *Client
}

// List returns identity groups.
func (s *IdentityGroupsService) List(ctx context.Context, opts ...ListOptions) (IdentityGroupsResponse, error) {
	return s.c.GetIdentitiesGroups(ctx, opts...)
}

// Get returns one identity group.
func (s *IdentityGroupsService) Get(ctx context.Context, groupID string) (IdentityGroup, error) {
	return s.c.GetIdentityGroup(ctx, groupID)
}

// IdentityLDAPService groups LDAP configuration operations.
type IdentityLDAPService struct {
	c *Client
}

// RefreshCache triggers an identities cache refresh.
func (s *IdentityLDAPService) RefreshCache(ctx context.Context) error {
	return s.c.RefreshIdentitiesCache(ctx)
}

// GetUser returns the LDAP user provider configuration.
func (s *IdentityLDAPService) GetUser(ctx context.Context) (map[string]any, error) {
	return s.c.GetIdentitiesLDAPUser(ctx)
}

// PatchUser updates the LDAP user provider configuration.
func (s *IdentityLDAPService) PatchUser(ctx context.Context, updates map[string]any) error {
	return s.c.PatchIdentitiesLDAPUser(ctx, updates)
}

// UpdateObjectFilter updates the LDAP object filter from usernames.
func (s *IdentityLDAPService) UpdateObjectFilter(ctx context.Context, usernames []string) error {
	return s.c.UpdateIdentitiesLDAPObjectFilter(ctx, usernames)
}
