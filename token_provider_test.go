package viya

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrInvalidParameterError(t *testing.T) {
	t.Parallel()

	err := &ErrInvalidParameter{Parameter: "jobID", Reason: "must not be empty"}
	assert.Equal(t, "invalid parameter jobID: must not be empty", err.Error())
	assert.False(t, errors.Is(err, ErrViyaAuthFailed))
}

func TestErrViyaAuthFailedSentinel(t *testing.T) {
	t.Parallel()
	assert.ErrorIs(t, ErrViyaAuthFailed, ErrViyaAuthFailed)
}

func TestNewClientWithAllOptions(t *testing.T) {
	t.Parallel()

	baseURL, err := url.Parse("https://viya.example.com")
	require.NoError(t, err)

	client, err := New(
		WithBaseURL(baseURL),
		WithRoundTripper(nil),
		WithTokenProvider(staticTokenProvider("test-token")),
	)
	require.NoError(t, err)
	assert.NotNil(t, client)
}

func TestNewRejectsMiddlewareAndTokenProvider(t *testing.T) {
	t.Parallel()

	baseURL, err := url.Parse("https://viya.example.com")
	require.NoError(t, err)

	_, err = New(
		WithBaseURL(baseURL),
		WithTokenProvider(staticTokenProvider("token-from-provider")),
		WithRequestMiddleware(func(*http.Request) error {
			return nil
		}),
	)
	require.Error(t, err)
}
