package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

// handleAccess handles authenticated and authorized requests.
func handleAccess(c *gin.Context) {
	var req AccessRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if req.Method != http.MethodGet || req.Action != "read" {
		c.JSON(http.StatusForbidden, gin.H{
			"decision": "DENY",
			"reason":   "unsupported method or action",
		})
		return
	}

	// 1. Authentication remains backed by the existing Blockchain Identity.
	if err := verifyAccess(req); err != nil {
		if auditErr := recordAudit(req.DID, req.Resource, req.Action, "DENY", err.Error(), req); auditErr != nil {
			log.Printf("Failed to record DENY audit: %v", auditErr)
		}
		c.JSON(http.StatusUnauthorized, gin.H{"decision": "DENY", "reason": err.Error()})
		return
	}

	// 2. Resource must still exist on Blockchain. Dashboard registration does
	// not create or modify Blockchain Resource records.
	_, exists := getResource(req.Resource)
	if !exists {
		reason := "resource not found on blockchain"
		if auditErr := recordAudit(req.DID, req.Resource, req.Action, "DENY", reason, req); auditErr != nil {
			log.Printf("Failed to record DENY audit: %v", auditErr)
		}
		c.JSON(http.StatusForbidden, gin.H{"decision": "DENY", "reason": reason})
		return
	}

	// 3. Resolve the routing information independently from Blockchain.
	registered, err := getResourceEndpoint(req.Resource)
	if err != nil {
		reason := err.Error()
		if errorsIsResourceNotFound(err) {
			reason = "resource endpoint not registered"
		}
		if auditErr := recordAudit(req.DID, req.Resource, req.Action, "DENY", reason, req); auditErr != nil {
			log.Printf("Failed to record DENY audit: %v", auditErr)
		}
		status := http.StatusServiceUnavailable
		if errorsIsResourceNotFound(err) {
			status = http.StatusForbidden
		}
		c.JSON(status, gin.H{"decision": "DENY", "reason": reason})
		return
	}

	if !validRegisteredPath(req.Path, registered.BasePath) {
		reason := "request path does not match registered resource base path"
		if auditErr := recordAudit(req.DID, req.Resource, req.Action, "DENY", reason, req); auditErr != nil {
			log.Printf("Failed to record DENY audit: %v", auditErr)
		}
		c.JSON(http.StatusForbidden, gin.H{"decision": "DENY", "reason": reason})
		return
	}

	// 4. Authorization - PDP (unchanged).
	allowed, reason := checkAccess(req.DID, req.Resource, req.Action)
	decision := "DENY"
	if allowed {
		decision = "ALLOW"
	}

	// 5. Audit (unchanged).
	if auditErr := recordAudit(req.DID, req.Resource, req.Action, decision, reason, req); auditErr != nil {
		log.Printf("Failed to record %s audit: %v", decision, auditErr)
		if allowed {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"decision": "DENY",
				"reason":   "failed to record audit on blockchain",
			})
			return
		}
	}

	// 6. PEP enforcement.
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"decision": "DENY", "reason": reason})
		return
	}

	// 7. Forward to the endpoint registered by the administrator.
	proxyToResource(c, req, registered)
}

func errorsIsResourceNotFound(err error) bool {
	return err == errResourceEndpointNotFound
}

func validRegisteredPath(requestPath, basePath string) bool {
	if requestPath == "" || !strings.HasPrefix(requestPath, "/") || strings.Contains(requestPath, "?") || strings.Contains(requestPath, "#") || strings.Contains(requestPath, "\\") {
		return false
	}
	if path.Clean(requestPath) != requestPath || strings.Contains(requestPath, "..") {
		return false
	}
	basePath = strings.TrimSuffix(basePath, "/")
	if basePath == "" {
		basePath = "/"
	}
	if basePath == "/" {
		return true
	}
	return requestPath == basePath || strings.HasPrefix(requestPath, basePath+"/")
}

func proxyToResource(c *gin.Context, req AccessRequest, registered ResourceEndpoint) {
	target, err := url.Parse(registered.Endpoint)
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		c.JSON(http.StatusBadGateway, gin.H{"decision": "DENY", "reason": "invalid registered resource endpoint"})
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Director = func(r *http.Request) {
		r.Method = req.Method
		r.URL.Scheme = target.Scheme
		r.URL.Host = target.Host
		r.URL.Path = req.Path
		r.URL.RawPath = ""
		r.URL.RawQuery = ""
		r.Host = target.Host

		// Gateway consumed the JSON AccessRequest; the protected API receives GET.
		r.Body = http.NoBody
		r.ContentLength = 0
		r.Header.Del("Content-Length")
		r.Header.Del("Transfer-Encoding")

		// Never trust a client-supplied identity header.
		r.Header.Del("X-Authenticated-DID")
		r.Header.Set("X-Authenticated-DID", req.DID)
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Resource proxy error: %v", err)
		http.Error(w, "Protected Resource unavailable", http.StatusBadGateway)
	}
	proxy.ServeHTTP(c.Writer, c.Request)
}

// proxyAdminDashboard exposes the Resource Service dashboard through Gateway.
// The Resource Service remains private; browser traffic reaches it only here.
func proxyAdminDashboard(c *gin.Context) {
	baseURL, err := resourceServiceURL()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	target, err := url.Parse(baseURL)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "invalid Resource Service URL"})
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Admin dashboard proxy error: %v", err)
		http.Error(w, "Admin Dashboard unavailable", http.StatusBadGateway)
	}
	proxy.ServeHTTP(c.Writer, c.Request)
}
