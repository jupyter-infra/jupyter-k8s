/*
Copyright (c) Amazon Web Services
Distributed under the terms of the MIT license
*/

package authmiddleware

import (
	"net/http"
	"net/url"

	"github.com/jupyter-infra/jupyter-k8s/internal/jwt"
)

// handleBearerAuth handles bearer token authentication requests
// Takes short lived JWT tokens from Authorization header or URL parameter and exchanges them for session cookies
func (s *Server) handleBearerAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the original forwarded URI which contains the token
	forwardedURI := r.Header.Get(HeaderForwardedURI)
	if forwardedURI == "" {
		s.logger.Error("Missing forwarded URI header")
		http.Error(w, "Missing "+HeaderForwardedURI+" header", http.StatusBadRequest)
		return
	}

	// Parse the forwarded URI to extract query parameters
	parsedURL, err := url.Parse(forwardedURI)
	if err != nil {
		s.logger.Error("Invalid forwarded URI", "uri", forwardedURI, "error", err)
		http.Error(w, "Invalid forwarded URI", http.StatusBadRequest)
		return
	}

	// Extract token: prefer Authorization header, fall back to URL query parameter
	var token string
	if authHeader := r.Header.Get(HeaderAuthorization); authHeader != "" {
		extracted, err := ExtractBearerToken(authHeader)
		if err != nil {
			s.logger.Error("Invalid Authorization header", "error", err)
			http.Error(w, "Invalid Authorization header", http.StatusBadRequest)
			return
		}
		token = extracted
	} else {
		token = parsedURL.Query().Get("token")
	}

	if token == "" {
		s.logger.Error("Missing token: provide Authorization: Bearer header or ?token= query parameter",
			"forwarded_uri", forwardedURI)
		http.Error(w, "Missing token parameter", http.StatusBadRequest)
		return
	}

	// Get headers for path/host extraction
	fullPath := forwardedURI
	host := r.Header.Get(HeaderForwardedHost)

	// Validate required headers
	if host == "" {
		s.logger.Error("Missing forwarded host header")
		http.Error(w, "Missing "+HeaderForwardedHost+" header", http.StatusBadRequest)
		return
	}

	// Extract base app path for validation
	appPath := ExtractAppPath(fullPath, s.config.PathRegexPattern)
	s.logger.Debug("Extracted app path for validation", "full_path", fullPath, "app_path", appPath)

	// Delegate to BearerTokenReview API for token verification
	wsInfo, err := s.ExtractWorkspaceInfo(r)
	if err != nil {
		s.logger.Error("Failed to extract workspace info", "error", err)
		http.Error(w, "Failed to extract workspace info", http.StatusBadRequest)
		return
	}

	reviewStatus, err := s.createBearerTokenReview(r.Context(), token, wsInfo.Namespace)
	if err != nil {
		s.logger.Error("BearerTokenReview failed", "error", err)
		http.Error(w, "Token verification failed", http.StatusInternalServerError)
		return
	}

	if !reviewStatus.Authenticated {
		s.logger.Error("Bearer token not authenticated", "error", reviewStatus.Error)
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	tokenAppPath := ExtractAppPath(reviewStatus.Path, s.config.PathRegexPattern)
	if tokenAppPath != appPath {
		s.logger.Error("Token path mismatch", "token_path", reviewStatus.Path,
			"token_app_path", tokenAppPath, "request_path", appPath)
		http.Error(w, "Token path mismatch", http.StatusForbidden)
		return
	}

	// Same check as /verify: the token must have been issued for this host.
	if reviewStatus.Domain != host {
		s.logger.Warn("Domain mismatch", "token_domain", reviewStatus.Domain, "request_domain", host)
		http.Error(w, "Domain not authorized", http.StatusForbidden)
		return
	}

	user := reviewStatus.User.Username
	uid := reviewStatus.User.UID
	groups := reviewStatus.User.Groups
	extra := reviewStatus.User.Extra

	// Generate new long-term session token
	sessionToken, err := s.jwtManager.GenerateToken(
		user, groups, uid, extra, appPath, host, jwt.TokenTypeSession)
	if err != nil {
		s.logger.Error("Failed to generate session token", "error", err, "user", user)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Set session cookie using appPath and same domain as JWT token
	s.cookieManager.SetCookie(w, sessionToken, appPath, host)

	// Log successful token exchange
	s.logger.Info("Token exchange successful",
		"user", user,
		"path", appPath,
		"host", host)

	w.WriteHeader(http.StatusOK)
}
