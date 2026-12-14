/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package authmiddleware

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jupyter-infra/jupyter-k8s/internal/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newSubdomainServer uses the aws-hyperpod chart's subdomain routing settings.
func newSubdomainServer(t *testing.T, reviewDomain string, cookieSet *bool) (*Server, *MockK8sServer) {
	mockServer := NewMockK8sServer(t)
	response := CreateBearerTokenReviewResponse(
		"team-b", true, "/", testUserValue, testUIDValue, []string{testUsersValue}, nil, "")
	response.Status.Domain = reviewDomain
	mockServer.SetupServerBearerTokenReview200OK(response)

	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	server := &Server{
		logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		restClient: restClient,
		jwtManager: &MockJWTHandler{
			GenerateTokenFunc: func(string, []string, string, map[string][]string, string, string, string) (string, error) {
				return testSessionToken, nil
			},
		},
		cookieManager: &MockCookieHandler{
			SetCookieFunc: func(http.ResponseWriter, string, string, string) { *cookieSet = true },
		},
		config: &Config{
			PathRegexPattern:                 "^(/).*$",
			RoutingMode:                      RoutingModeSubdomain,
			WorkspaceNameSubdomainRegex:      "^(.*)-[^-]+$",
			WorkspaceNamespaceSubdomainRegex: "^.*-([^-]+)$",
		},
	}
	return server, mockServer
}

func subdomainHost(name, namespace string) string {
	return name + "-" + workspace.EncodeNamespaceB32(namespace) + ".spaces.example.com"
}

func bearerAuthRequest(host string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/bearer-auth", nil)
	req.Header.Set(HeaderForwardedURI, "/bearer-auth?token=bootstrap-token")
	req.Header.Set(HeaderForwardedHost, host)
	return req
}

func TestHandleBearerAuth_Subdomain_RejectsHostMismatch(t *testing.T) {
	cases := map[string]struct{ tokenHost, requestHost string }{
		"different workspace, same namespace":  {subdomainHost("ws-a", "team-b"), subdomainHost("ws-b", "team-b")},
		"same workspace name, other namespace": {subdomainHost("ws-b", "team-a"), subdomainHost("ws-b", "team-b")},
		"different workspace and namespace":    {subdomainHost("ws-a", "team-a"), subdomainHost("ws-b", "team-b")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var cookieSet bool
			server, mockServer := newSubdomainServer(t, tc.tokenHost, &cookieSet)
			defer mockServer.Close()

			w := httptest.NewRecorder()
			server.handleBearerAuth(w, bearerAuthRequest(tc.requestHost))

			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.False(t, cookieSet, "cookie should not be set")
		})
	}
}

func TestHandleBearerAuth_Subdomain_AcceptsMatchingHost(t *testing.T) {
	host := subdomainHost("ws-b", "team-b")

	var cookieSet bool
	server, mockServer := newSubdomainServer(t, host, &cookieSet)
	defer mockServer.Close()

	w := httptest.NewRecorder()
	server.handleBearerAuth(w, bearerAuthRequest(host))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, cookieSet)
}
