package viya

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// SAS Viya Identities API reference:
// https://developer.sas.com/rest-apis/identities

// RefreshIdentitiesCache triggers a refresh of the identities cache in SAS Viya.
func (c *Client) RefreshIdentitiesCache(ctx context.Context) error {
	_, err := c.do(ctx, "RefreshIdentitiesCache", apiCall{
		method: http.MethodPost,
		path:   "/identities/cache/refreshes",
		accept: AcceptErrorOnly,
	})
	return err
}

// IdentityUser describes a user entry returned by the SAS Viya Identities API.
type IdentityUser struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProviderID  string `json:"providerId"`
	Type        string `json:"type"`
	Description string `json:"description"`
	State       string `json:"state"`
}

// IdentityUsersResponse is a collection of SAS Viya identity users.
type IdentityUsersResponse = ListResponse[IdentityUser]

// GetIdentitiesUsers returns up to 100 SAS Viya identity users.
func (c *Client) GetIdentitiesUsers(ctx context.Context, opts ...ListOptions) (identitiesUserResp IdentityUsersResponse, err error) {
	options := firstListOptions(opts)
	if options.Limit <= 0 {
		options.Limit = 100
	}

	_, err = c.do(ctx, "GetIdentitiesUsers", apiCall{
		method: http.MethodGet,
		path:   "/identities/users",
		accept: AcceptCollection,
		query:  listQuery(options),
		result: &identitiesUserResp,
	})
	return identitiesUserResp, err
}

// GetCurrentIdentityUser returns the identity represented by the current
// bearer token. It uses the documented @currentUser resource instead of
// assuming that the first user in a directory listing is the caller.
func (c *Client) GetCurrentIdentityUser(ctx context.Context) (resp IdentityUser, err error) {
	_, err = c.do(ctx, "GetCurrentIdentityUser", apiCall{
		method: http.MethodGet,
		path:   "/identities/users/@currentUser",
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// IdentityGroup describes a group entry returned by the SAS Viya Identities API.
type IdentityGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ProviderID  string `json:"providerId"`
	Type        string `json:"type"`
	Description string `json:"description"`
	State       string `json:"state"`
}

// IdentityGroupsResponse is a collection of SAS Viya identity groups.
type IdentityGroupsResponse = ListResponse[IdentityGroup]

// GetIdentitiesGroups returns up to 100 SAS Viya identity groups.
func (c *Client) GetIdentitiesGroups(ctx context.Context, opts ...ListOptions) (identitiesGroupResp IdentityGroupsResponse, err error) {
	options := firstListOptions(opts)
	if options.Limit <= 0 {
		options.Limit = 100
	}

	_, err = c.do(ctx, "GetIdentitiesGroups", apiCall{
		method: http.MethodGet,
		path:   "/identities/groups",
		accept: AcceptCollection,
		query:  listQuery(options),
		result: &identitiesGroupResp,
	})
	return identitiesGroupResp, err
}

// GetIdentityGroup returns one SAS Viya identity group.
func (c *Client) GetIdentityGroup(ctx context.Context, groupID string) (resp IdentityGroup, err error) {
	if err := requireNonEmpty("groupID", groupID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetIdentityGroup", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/identities/groups/%s", groupID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// NOTE: The following identities helpers are not verified against a live SAS Viya deployment.
// LDAP group-based access control is recommended over manual objectFilter management
// since the provider has already switched to group-based configuration.

// GetIdentitiesLDAPUser retrieves the LDAP user provider configuration.
//
// The configuration service returns dynamic payloads, so the configuration is
// represented as map[string]any.
func (c *Client) GetIdentitiesLDAPUser(ctx context.Context) (map[string]any, error) {
	config, err := c.GetConfiguration(ctx, "sas.identities.providers.ldap.user")
	if err != nil {
		return nil, err
	}
	if len(config.Items) == 0 || config.Items[0] == nil {
		return nil, errors.New("configuration response has no items")
	}

	return config.Items[0], nil
}

// PatchIdentitiesLDAPUser updates the LDAP provider configuration with the supplied values.
func (c *Client) PatchIdentitiesLDAPUser(ctx context.Context, updates map[string]any) error {
	conf, err := c.GetIdentitiesLDAPUser(ctx)
	if err != nil {
		return err
	}

	// apply updates
	for k, v := range updates {
		conf[k] = v
	}

	// find the update link safely
	linksAny, ok := conf["links"]
	if !ok {
		return errors.New("configuration has no links")
	}
	linksSlice, ok := linksAny.([]any)
	if !ok {
		return errors.New("configuration links has unexpected type")
	}

	var link Link
	for _, linkItem := range linksSlice {
		linkMap, ok := linkItem.(map[string]any)
		if !ok {
			continue
		}
		if rel, _ := linkMap["rel"].(string); rel == "update" {
			link = Link{
				Href:   strOrEmpty(linkMap["href"]),
				Method: strOrEmpty(linkMap["method"]),
				Rel:    rel,
				URI:    strOrEmpty(linkMap["uri"]),
				Type:   strOrEmpty(linkMap["type"]),
			}
			break
		}
	}
	if link.Href == "" || link.Method == "" {
		return errors.New("update link not found in configuration")
	}

	if !allowedLinkMethod(link.Method) {
		return fmt.Errorf("%w: method %q", ErrUnsafeLink, link.Method)
	}
	target, err := c.Resolve(link.Href)
	if err != nil {
		return err
	}

	_, err = c.do(ctx, "PatchIdentitiesLDAPUser", apiCall{
		method:      strings.ToUpper(strings.TrimSpace(link.Method)),
		path:        target.String(),
		accept:      AcceptJSONError,
		contentType: link.Type,
		body:        conf,
	})
	return err
}

// UpdateIdentitiesLDAPObjectFilter updates the LDAP object filter to include only the specified usernames.
func (c *Client) UpdateIdentitiesLDAPObjectFilter(ctx context.Context, usernames []string) error {
	var accountNames []string
	for _, username := range usernames {
		if username == "" {
			continue
		}
		accountNames = append(accountNames, fmt.Sprintf("(sAMAccountName=%s)", username))
	}

	if len(accountNames) == 0 {
		return errors.New("no usernames provided for LDAP object filter update")
	}

	updates := map[string]any{
		"objectFilter": fmt.Sprintf("(&(|%s)(objectClass=user))", strings.Join(accountNames, "")),
	}
	if err := c.PatchIdentitiesLDAPUser(ctx, updates); err != nil {
		return fmt.Errorf("updating LDAP object filter for %s: %w", strings.Join(usernames, ", "), err)
	}
	return nil
}

// strOrEmpty returns v as a string, or "" if v is not a string.
func strOrEmpty(v any) string {
	s, _ := v.(string)
	return s
}
