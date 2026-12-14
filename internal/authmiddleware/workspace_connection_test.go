/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package authmiddleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jupyter-infra/jupyter-k8s/internal/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// TestDefaultNamespace is the default namespace used in tests
	TestDefaultNamespace = "default"
	// TestWorkspaceName is the default workspace name used in tests
	TestWorkspaceName = "myworkspace"
	// Test paths
	testWorkspacePath = "/workspaces/default/myworkspace/lab"
	// ExpectApiGroup
	expectApiGroupVersion = "connection.workspace.jupyter.org/v1alpha1"
	// Test user constants
	testUserValue   = "test-user"
	testUIDValue    = "test-uid"
	testPathValue   = "/workspaces/ns1/app1"
	testDomainValue = "example.com"
	// Session token returned by mocked JWT handlers
	testSessionToken = "session-token"

	// Additional shared test constants (extracted for goconst)
	testOidcPrefix                  = "oidc:"
	testClientID                    = "test-client-id"
	testInvalidValue                = "invalid"
	testClientValue                 = "test-client"
	testSecretValue                 = "test-secret"
	testDexURL                      = "https://dex.example.com"
	testRootPathLabel               = "Root path"
	testAuthCookieName              = "test_auth"
	testPathNamespace1              = "/workspaces/namespace1/app1"
	testPathNamespace1Lab           = "/workspaces/namespace1/app1/lab"
	testAPIStatusPath               = "/api/v1/status"
	testWorkspace1Host              = "workspace1.example.com"
	testWorkspace1                  = "workspace1"
	testNamespaceValue              = "test-namespace"
	testJohndoe                     = "johndoe"
	testAdminValue                  = "admin"
	testUsersValue                  = "users"
	testDexIssuerURL                = "https://example.com/dex"
	testOrg1Team1                   = "org1:team1"
	testOrg1Team2                   = "org1:team2"
	testTeam1                       = "team1"
	testTeam2                       = "team2"
	testGithubOrgTeam               = "github:org:team"
	testGithubOrg1Team1             = "github:org1:team1"
	testIssuerURL                   = "https://test-issuer.example.com"
	testPrefixValue                 = "test-prefix:"
	testGroup1                      = "group1"
	testUserUID                     = "user-uid"
	testUIDPlain                    = "testuid"
	testUserString                  = "user"
	testAbcValue                    = "abc"
	testMyApp                       = "myApp"
	testTenant1                     = "tenant1"
	testWorkspaceNameSubdomainRegex = "^([^-]+)-.*$"
	testDevValue                    = "dev"
	testGithubOrg1Team2             = "github:org1:team2"
	testGroup2                      = "group2"
	testSystemMasters               = "system:masters"
)

// createTestRequest creates a test HTTP request with the given path in X-Forwarded-URI header
func createTestRequest(path string) *http.Request {
	req, _ := http.NewRequest("GET", "/", nil)
	req.Header.Set(HeaderForwardedURI, path)
	return req
}

func TestExtractWorkspaceInfoWithDefaultRegexes(t *testing.T) {
	// Set up server with default regex patterns
	server := &Server{
		config: &Config{
			RoutingMode:                 DefaultRoutingMode,
			WorkspaceNamespacePathRegex: DefaultWorkspaceNamespacePathRegex,
			WorkspaceNamePathRegex:      DefaultWorkspaceNamePathRegex,
		},
		logger: slog.Default(),
	}

	testCases := []struct {
		name       string
		path       string
		expectInfo *WorkspaceInfo
		expectErr  bool
	}{
		{
			name: "Standard workspace path",
			path: "/workspaces/default/myApp",
			expectInfo: &WorkspaceInfo{
				Namespace: TestDefaultNamespace,
				Name:      testMyApp,
			},
			expectErr: false,
		},
		{
			name: "Path with lab suffix",
			path: "/workspaces/default/myApp/lab",
			expectInfo: &WorkspaceInfo{
				Namespace: TestDefaultNamespace,
				Name:      testMyApp,
			},
			expectErr: false,
		},
		{
			name: "Path with notebooks suffix",
			path: "/workspaces/default/myApp/notebooks/mynb.ipynb",
			expectInfo: &WorkspaceInfo{
				Namespace: TestDefaultNamespace,
				Name:      testMyApp,
			},
			expectErr: false,
		},
		{
			name: "Different namespace and app name",
			path: "/workspaces/ns/app",
			expectInfo: &WorkspaceInfo{
				Namespace: "ns",
				Name:      "app",
			},
			expectErr: false,
		},
		{
			name:       "Root path should error",
			path:       "/",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Non-workspaces path should error",
			path:       "/not-workspaces/default/myApp",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Missing app name should error",
			path:       "/workspaces/myApp",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Empty namespace should error",
			path:       "/workspaces//myApp",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Missing app name at end should error",
			path:       "/workspaces/",
			expectInfo: nil,
			expectErr:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := createTestRequest(tc.path)
			info, err := server.ExtractWorkspaceInfo(req)

			if tc.expectErr {
				assert.Error(t, err)
				assert.Nil(t, info)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, info)
				assert.Equal(t, tc.expectInfo.Namespace, info.Namespace)
				assert.Equal(t, tc.expectInfo.Name, info.Name)
			}
		})
	}
}

func TestExtractWorkspaceInfoWithCustomRegexes(t *testing.T) {
	// Set up server with custom regex patterns for a path like /services/[ws-ns]/workspaces/[ws-name]
	server := &Server{
		config: &Config{
			RoutingMode:                 DefaultRoutingMode,
			WorkspaceNamespacePathRegex: `^/services/([^/]+)/workspaces/[^/]+`,
			WorkspaceNamePathRegex:      `^/services/[^/]+/workspaces/([^/]+)`,
		},
		logger: slog.Default(),
	}

	testCases := []struct {
		name       string
		path       string
		expectInfo *WorkspaceInfo
		expectErr  bool
	}{
		{
			name: "Standard custom path format",
			path: "/services/tenant1/workspaces/workspace1",
			expectInfo: &WorkspaceInfo{
				Namespace: testTenant1,
				Name:      testWorkspace1,
			},
			expectErr: false,
		},
		{
			name: "Path with lab suffix",
			path: "/services/tenant1/workspaces/workspace1/lab",
			expectInfo: &WorkspaceInfo{
				Namespace: testTenant1,
				Name:      testWorkspace1,
			},
			expectErr: false,
		},
		{
			name: "Path with notebooks suffix",
			path: "/services/tenant1/workspaces/workspace1/notebooks/file.ipynb",
			expectInfo: &WorkspaceInfo{
				Namespace: testTenant1,
				Name:      testWorkspace1,
			},
			expectErr: false,
		},
		{
			name:       "Wrong path structure should error",
			path:       "/workspaces/default/myApp",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Root path should error",
			path:       "/",
			expectInfo: nil,
			expectErr:  true,
		},
		{
			name:       "Incomplete path should error",
			path:       "/services/tenant1",
			expectInfo: nil,
			expectErr:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := createTestRequest(tc.path)
			info, err := server.ExtractWorkspaceInfo(req)

			if tc.expectErr {
				assert.Error(t, err)
				assert.Nil(t, info)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, info)
				assert.Equal(t, tc.expectInfo.Namespace, info.Namespace)
				assert.Equal(t, tc.expectInfo.Name, info.Name)
			}
		})
	}
}

func TestCreateConnectionAccessReview_ReturnsErrorWhenK8SClientNotSet(t *testing.T) {
	// Create a server with no REST client
	server := &Server{
		config:     &Config{},
		logger:     slog.Default(),
		restClient: nil,
	}

	// Try to check permission
	result, err := server.createConnectionAccessReview(
		context.TODO(), // Use context.TODO instead of nil
		testUserValue,
		[]string{testGroup1, testGroup2},
		TestDefaultNamespace,
		testWorkspace1,
		"test-uid1",
		nil,
	)

	// Verify that we get an error and false
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "REST client not initialized")
}

func TestCreateConnectionAccessReview_CallsCreateAccessReview(t *testing.T) {
	// Define test username and groups
	username := testUserValue
	groups := []string{testGroup1, testGroup2}
	uid := "test-uid1"
	namespace := "testNamespace"
	workspaceName := "testWorkspaceName"

	// Create a mock K8s server for testing
	mockServer := NewMockK8sServer(t)
	defer mockServer.Close()

	// mock response
	reason := "User owner of private Workspace"
	mockedResponse := CreateConnectionAccessReviewResponse(
		namespace,
		workspaceName,
		username,
		groups,
		uid,
		true,  // allowed
		false, // not found
		reason,
	)

	// Set up the mock server to return a success response
	mockServer.SetupServer200OK(mockedResponse)

	// Create a REST client pointing to our test server
	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	// Create a server with our mock REST client
	server := &Server{
		config:     &Config{},
		logger:     slog.Default(),
		restClient: restClient,
	}

	// Expected path for the connection access review
	expectedPath := fmt.Sprintf("/apis/%s/namespaces/%s/connectionaccessreviews",
		expectApiGroupVersion, namespace)

	// Call the method being tested
	response, err := server.createConnectionAccessReview(
		context.Background(),
		username,
		groups,
		namespace,
		workspaceName,
		"test-uid2",
		nil,
	)

	// Verify the results
	assert.NoError(t, err)
	assert.True(t, response.Allowed)
	assert.False(t, response.NotFound)
	assert.Equal(t, reason, response.Reason)

	// Verify the request was made with the correct path
	mockServer.AssertRequestPath(expectedPath)

	// Verify the request was made with POST method
	mockServer.AssertRequestMethod("POST")
}

func TestCreateConnectionAccessReview_ReturnsError_WhenApiCallFails(t *testing.T) {
	// Create a mock K8s server for testing
	mockServer := NewMockK8sServer(t)
	defer mockServer.Close()

	// Set up the mock server to returns a permission error
	mockServer.SetupServer404NotFound()

	// Create a REST client pointing to our test server
	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	// Create a server with our mock REST client
	server := &Server{
		config:     &Config{},
		logger:     slog.Default(),
		restClient: restClient,
	}

	// Define test values
	username := testUserValue
	groups := []string{testGroup1, testGroup2}
	namespace := "testNamespace2"
	workspaceName := "testWorkspaceName2"

	// Call the method being tested
	response, err := server.createConnectionAccessReview(
		context.Background(),
		username,
		groups,
		namespace,
		workspaceName,
		"test-uid3",
		nil,
	)

	assert.Error(t, err, "Expected error for Internal server error response")
	assert.Nil(t, response)
}

func TestVerifyWorkspaceAccess_ReturnsResultInfoAndNoError_WhenAccessReviewSucceeds(t *testing.T) {
	// Define test values
	username := testUserValue
	groups := []string{testGroup1, testGroup2}
	uid := "test-uid4"
	namespace := TestDefaultNamespace
	workspaceName := TestWorkspaceName

	// Mock response
	reason := "Workspace not found"
	mockedResponse := CreateConnectionAccessReviewResponse(
		namespace,
		workspaceName,
		username,
		groups,
		uid,
		false, // allowed
		true,  // not found
		reason,
	)

	// Create a mock K8s server for testing
	mockServer := NewMockK8sServer(t)
	defer mockServer.Close()

	// Set up the mock server to return a 200 OK response
	mockServer.SetupServer200OK(mockedResponse)

	// Create a REST client pointing to our test server
	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	// Create a server with our mock REST client and workspace path regex patterns
	server := &Server{
		config: &Config{
			RoutingMode:                 DefaultRoutingMode,
			WorkspaceNamespacePathRegex: DefaultWorkspaceNamespacePathRegex,
			WorkspaceNamePathRegex:      DefaultWorkspaceNamePathRegex,
		},
		logger:     slog.Default(),
		restClient: restClient,
	}

	// Use the predefined test workspace path
	path := testWorkspacePath

	// Call the method being tested
	req := createTestRequest(path)
	response, workspaceInfo, err := server.VerifyWorkspaceAccess(
		context.Background(),
		req,
		username,
		groups,
		uid,
		nil,
	)

	// Verify the results - should be allowed with no error
	assert.NoError(t, err, "Expected no error for successful access")
	assert.NotNil(t, response, "Expected ConnectionAccessReview.Status not to be nil")
	assert.False(t, response.Allowed)
	assert.True(t, response.NotFound)
	assert.Equal(t, reason, response.Reason)
	assert.Equal(t, TestWorkspaceName, workspaceInfo.Name, "Expected workspace name to be 'myworkspace'")
	assert.NotNil(t, workspaceInfo, "Expected workspace info to be returned")
	assert.Equal(t, TestDefaultNamespace, workspaceInfo.Namespace, "Expected namespace to be 'default'")
	assert.Equal(t, TestWorkspaceName, workspaceInfo.Name, "Expected workspace name to be 'myworkspace'")

	// Verify the request was made to the correct URL
	expectedPath := fmt.Sprintf("/apis/%s/namespaces/%s/connectionaccessreviews",
		expectApiGroupVersion, workspaceInfo.Namespace)
	mockServer.AssertRequestPath(expectedPath)
}

func TestVerifyWorkspaceAccess_ReturnsNilAndNoError_WhenPathInterpolationFails(t *testing.T) {
	// Create a mock K8s server for testing - we won't actually use this
	// since we expect the path interpolation to fail before reaching the API
	mockServer := NewMockK8sServer(t)
	defer mockServer.Close()

	// Set up the mock server to return a 200 OK response in case the test reaches it
	mockServer.SetupServerEmpty200OK()

	// Create a REST client pointing to our test server
	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	// Create a server with our mock REST client
	// Use workspace path regex patterns that won't match the path we'll provide
	server := &Server{
		config: &Config{
			RoutingMode: DefaultRoutingMode,
			// Expecting a different path format, not matching /workspaces/xxx/xxx
			WorkspaceNamespacePathRegex: `^/different/([^/]+)/path/[^/]+`,
			WorkspaceNamePathRegex:      `^/different/[^/]+/path/([^/]+)`,
		},
		logger:     slog.Default(),
		restClient: restClient,
	}

	// Define test values
	username := testUserValue
	groups := []string{testGroup1, testGroup2}
	uid := "test-uid5"
	// This path won't match the regex patterns configured above
	path := "/workspaces/default/myworkspace/lab"

	// Call the method being tested
	req := createTestRequest(path)
	response, workspaceInfo, err := server.VerifyWorkspaceAccess(
		context.Background(),
		req,
		username,
		groups,
		uid,
		nil,
	)

	assert.Error(t, err, "Expected error when path is invalid")
	assert.Nil(t, response, "Expected no ConnectionAccessReview response")
	assert.Nil(t, workspaceInfo, "Expected no workspace info to be returned")

	// Verify that no request was made to the API server
	assert.Nil(t, mockServer.GetLastRequest(), "Expected no request to be made to the API server")
}

func TestVerifyWorkspaceAccess_ReturnsNoResponseAndNoError_WhenAccessReviewFails(t *testing.T) {
	// Create a mock K8s server for testing
	mockServer := NewMockK8sServer(t)
	defer mockServer.Close()

	// Set up the mock server to return a 403 Forbidden response
	mockServer.SetupServer403Forbidden()

	// Create a REST client pointing to our test server
	restClient, err := mockServer.CreateRESTClient()
	require.NoError(t, err)

	// Create a server with our mock REST client and workspace path regex patterns
	server := &Server{
		config: &Config{
			RoutingMode:                 DefaultRoutingMode,
			WorkspaceNamespacePathRegex: DefaultWorkspaceNamespacePathRegex,
			WorkspaceNamePathRegex:      DefaultWorkspaceNamePathRegex,
		},
		logger:     slog.Default(),
		restClient: restClient,
	}

	// Define test values
	username := testUserValue
	groups := []string{testGroup1, testGroup2}
	uid := "test-uid6"
	// Use the predefined test workspace path
	path := testWorkspacePath

	// Call the method being tested
	req := createTestRequest(path)
	response, workspaceInfo, err := server.VerifyWorkspaceAccess(
		context.Background(),
		req,
		username,
		groups,
		uid,
		nil,
	)

	assert.Error(t, err, "Expected error when create ConnectionAccessReview fails")
	assert.Nil(t, response, "Expected ConnectionAccessReview response to be nil")
	assert.NotNil(t, workspaceInfo, "Expected workspace info to be returned")
	assert.Equal(t, TestDefaultNamespace, workspaceInfo.Namespace, "Expected namespace to be 'default'")
	assert.Equal(t, TestWorkspaceName, workspaceInfo.Name, "Expected workspace name to be 'myworkspace'")
}

func TestExtractWorkspaceInfo_SubdomainMode(t *testing.T) {
	config := &Config{
		RoutingMode:                      RoutingModeSubdomain,
		WorkspaceNameSubdomainRegex:      testWorkspaceNameSubdomainRegex,
		WorkspaceNamespaceSubdomainRegex: DefaultWorkspaceNameSubdomainRegex,
	}
	server := &Server{config: config}

	req := httptest.NewRequest("GET", "/bearer-auth", nil)
	req.Header.Set("X-Forwarded-Host", "myworkspace-mrswmylvnr2a.example.com")
	req.Header.Set("X-Forwarded-URI", "/bearer-auth")

	workspaceInfo, err := server.ExtractWorkspaceInfo(req)

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if workspaceInfo.Name != TestWorkspaceName {
		t.Errorf("expected workspace name 'myworkspace', got '%s'", workspaceInfo.Name)
	}
	if workspaceInfo.Namespace != TestDefaultNamespace {
		t.Errorf("expected namespace 'default', got '%s'", workspaceInfo.Namespace)
	}
}

func TestExtractWorkspaceInfo_PathMode(t *testing.T) {
	config := &Config{
		RoutingMode:                 RoutingModePath,
		WorkspaceNamePathRegex:      DefaultWorkspaceNamePathRegex,
		WorkspaceNamespacePathRegex: DefaultWorkspaceNamespacePathRegex,
	}
	server := &Server{config: config}

	req := httptest.NewRequest("GET", "/workspaces/default/myworkspace/bearer-auth", nil)
	req.Header.Set("X-Forwarded-Host", testDomainValue)
	req.Header.Set("X-Forwarded-URI", "/workspaces/default/myworkspace/bearer-auth")

	workspaceInfo, err := server.ExtractWorkspaceInfo(req)

	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if workspaceInfo.Name != TestWorkspaceName {
		t.Errorf("expected workspace name 'myworkspace', got '%s'", workspaceInfo.Name)
	}
	if workspaceInfo.Namespace != TestDefaultNamespace {
		t.Errorf("expected namespace 'default', got '%s'", workspaceInfo.Namespace)
	}
}

func TestExtractWorkspaceInfo_UnsupportedMode(t *testing.T) {
	config := &Config{
		RoutingMode: testInvalidValue,
	}
	server := &Server{config: config}

	req := httptest.NewRequest("GET", "/test", nil)

	_, err := server.ExtractWorkspaceInfo(req)

	if err == nil {
		t.Error("expected error for unsupported routing mode, got nil")
	}
	if !strings.Contains(err.Error(), "unsupported routing mode") {
		t.Errorf("expected routing mode error, got: %v", err)
	}
}

func TestExtractWorkspaceInfoFromPath_NamespaceMatchesButNameFails(t *testing.T) {
	server := &Server{
		config: &Config{
			RoutingMode:                 RoutingModePath,
			WorkspaceNamespacePathRegex: DefaultWorkspaceNamespacePathRegex,
			WorkspaceNamePathRegex:      `^/services/[^/]+/([^/]+)`, // won't match /workspaces paths
		},
		logger: slog.Default(),
	}

	req := createTestRequest("/workspaces/default/myapp")
	info, err := server.ExtractWorkspaceInfo(req)

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "failed to extract workspace name")
}

func TestExtractWorkspaceInfoFromSubdomain_NameMatchesButNamespaceFails(t *testing.T) {
	server := &Server{
		config: &Config{
			RoutingMode:                      RoutingModeSubdomain,
			WorkspaceNameSubdomainRegex:      testWorkspaceNameSubdomainRegex,
			WorkspaceNamespaceSubdomainRegex: `^NOMATCH$`, // won't match anything
		},
	}

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(HeaderForwardedHost, "myws-mrswmylvnr2a.example.com")
	req.Header.Set(HeaderForwardedURI, "/test")

	info, err := server.ExtractWorkspaceInfo(req)

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "failed to extract namespace from subdomain")
}

func TestExtractWorkspaceInfoFromSubdomain_MissingForwardedHost(t *testing.T) {
	server := &Server{
		config: &Config{
			RoutingMode:                      RoutingModeSubdomain,
			WorkspaceNameSubdomainRegex:      testWorkspaceNameSubdomainRegex,
			WorkspaceNamespaceSubdomainRegex: DefaultWorkspaceNameSubdomainRegex,
		},
	}

	req := httptest.NewRequest("GET", "/test", nil)
	// No X-Forwarded-Host header

	info, err := server.ExtractWorkspaceInfo(req)

	assert.Error(t, err)
	assert.Nil(t, info)
}

func TestCreateBearerTokenReview_ReturnsErrorWhenK8SClientNotSet(t *testing.T) {
	server := &Server{
		config:     &Config{},
		logger:     slog.Default(),
		restClient: nil,
	}

	result, err := server.createBearerTokenReview(context.TODO(), "token", TestDefaultNamespace)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "REST client not initialized")
}

func TestVerifyWorkspaceAccessFromJwt_ExtractWorkspaceInfoError(t *testing.T) {
	server := &Server{
		config: &Config{
			RoutingMode:                 RoutingModePath,
			WorkspaceNamespacePathRegex: `^/NOMATCH/([^/]+)`,
			WorkspaceNamePathRegex:      `^/NOMATCH/[^/]+/([^/]+)`,
		},
		logger: slog.Default(),
	}

	claims := &jwt.Claims{
		User:   testUserString,
		Groups: []string{"g1"},
	}

	req := createTestRequest("/workspaces/default/myapp/lab")
	result, wsInfo, err := server.VerifyWorkspaceAccessFromJwt(context.Background(), req, claims)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Nil(t, wsInfo)
}

func TestExtractWorkspaceInfo_SubdomainModeInvalidHost(t *testing.T) {
	config := &Config{
		RoutingMode:                      RoutingModeSubdomain,
		WorkspaceNameSubdomainRegex:      testWorkspaceNameSubdomainRegex,
		WorkspaceNamespaceSubdomainRegex: DefaultWorkspaceNameSubdomainRegex,
	}
	server := &Server{config: config}

	req := httptest.NewRequest("GET", "/bearer-auth", nil)
	req.Header.Set("X-Forwarded-Host", "noseparator.example.com") // No dash separator
	req.Header.Set("X-Forwarded-URI", "/bearer-auth")

	_, err := server.ExtractWorkspaceInfo(req)

	if err == nil {
		t.Error("expected error for invalid subdomain format, got nil")
	}
}
