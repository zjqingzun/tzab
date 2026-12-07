package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const adminSessionTTL = 8 * time.Hour

var (
	adminUsername         string
	adminPassword         string
	adminSessionSecret    []byte
	internalRegistryToken []byte
)

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func configureAdmin() {
	adminUsername = os.Getenv("ADMIN_USERNAME")
	adminPassword = os.Getenv("ADMIN_PASSWORD")
	adminSessionSecret = []byte(os.Getenv("ADMIN_SESSION_SECRET"))
	internalRegistryToken = []byte(os.Getenv("RESOURCE_INTERNAL_TOKEN"))

	if adminUsername == "" || adminPassword == "" || len(adminSessionSecret) < 32 || len(internalRegistryToken) < 32 {
		panic("ADMIN_USERNAME, ADMIN_PASSWORD, ADMIN_SESSION_SECRET and RESOURCE_INTERNAL_TOKEN must be configured; both secrets must be at least 32 characters")
	}
}

func registerAdminRoutes(router *gin.Engine) {
	router.GET("/admin", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(adminDashboardHTML))
	})
	router.POST("/admin/api/login", handleAdminLogin)
	router.POST("/admin/api/logout", requireAdminSession(), handleAdminLogout)
	router.GET("/admin/api/resources", requireAdminSession(), handleAdminListResources)
	router.POST("/admin/api/resources", requireAdminSession(), handleAdminCreateResource)

	// Gateway uses this private endpoint for resource-to-endpoint lookup.
	router.GET("/internal/resources/:id", handleInternalGetResource)
}

func handleAdminLogin(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username and password are required"})
		return
	}

	userOK := subtle.ConstantTimeCompare([]byte(req.Username), []byte(adminUsername)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(req.Password), []byte(adminPassword)) == 1
	if !userOK || !passOK {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid username or password"})
		return
	}

	cookieValue, err := createAdminSession()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create admin session"})
		return
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("zt_admin_session", cookieValue, int(adminSessionTTL.Seconds()), "/admin", "", os.Getenv("ADMIN_COOKIE_SECURE") == "true", true)
	c.JSON(http.StatusOK, gin.H{"message": "logged in"})
}

func handleAdminLogout(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("zt_admin_session", "", -1, "/admin", "", os.Getenv("ADMIN_COOKIE_SECURE") == "true", true)
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func requireAdminSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, err := c.Cookie("zt_admin_session")
		if err != nil || !validAdminSession(cookie) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "admin login required"})
			return
		}
		c.Next()
	}
}

func createAdminSession() (string, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	payload := strconv.FormatInt(time.Now().Add(adminSessionTTL).Unix(), 10) + ":" + hex.EncodeToString(random)
	mac := hmac.New(sha256.New, adminSessionSecret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload + ":" + hex.EncodeToString(mac.Sum(nil)))), nil
}

func validAdminSession(value string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return false
	}
	parts := strings.Split(string(decoded), ":")
	if len(parts) != 3 {
		return false
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	if time.Now().Unix() >= expires {
		return false
	}
	payload := parts[0] + ":" + parts[1]
	mac := hmac.New(sha256.New, adminSessionSecret)
	_, _ = mac.Write([]byte(payload))
	expected, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	return hmac.Equal(expected, mac.Sum(nil))
}

func handleAdminListResources(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"data": resourceRegistry.List()})
}

func handleAdminCreateResource(c *gin.Context) {
	var req RegisteredResource
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid resource payload"})
		return
	}
	if err := resourceRegistry.Add(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	saved, _ := resourceRegistry.Get(req.ResourceID)
	c.JSON(http.StatusCreated, gin.H{"message": "resource registered", "data": saved})
}

func handleInternalGetResource(c *gin.Context) {
	provided := c.GetHeader("X-Registry-Token")
	if subtle.ConstantTimeCompare([]byte(provided), internalRegistryToken) != 1 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	item, exists := resourceRegistry.Get(c.Param("id"))
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource endpoint not registered"})
		return
	}
	c.JSON(http.StatusOK, item)
}

const adminDashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Zero Trust · Resource Dashboard</title>
<style>
:root{font-family:Inter,system-ui,Arial,sans-serif;color:#172033;background:#f3f6fb}*{box-sizing:border-box}body{margin:0}.wrap{max-width:1040px;margin:42px auto;padding:0 18px}.top{display:flex;justify-content:space-between;align-items:center;margin-bottom:22px}.muted{color:#64748b}.card{background:white;border:1px solid #e2e8f0;border-radius:14px;padding:22px;margin-bottom:18px;box-shadow:0 5px 20px #0f172a08}h1{font-size:25px;margin:0}h2{font-size:18px;margin:0 0 16px}.grid{display:grid;grid-template-columns:1fr 1fr;gap:14px}label{display:block;font-size:13px;font-weight:650;margin-bottom:6px}input{width:100%;padding:11px 12px;border:1px solid #cbd5e1;border-radius:8px;font:inherit;margin-bottom:13px}button{border:0;border-radius:8px;background:#1d4ed8;color:white;padding:11px 16px;font-weight:650;cursor:pointer}button.secondary{background:#e2e8f0;color:#172033}.actions{display:flex;gap:10px;align-items:center}table{width:100%;border-collapse:collapse;font-size:14px}th,td{text-align:left;padding:12px 9px;border-bottom:1px solid #e2e8f0;overflow-wrap:anywhere}th{color:#64748b;font-size:12px;text-transform:uppercase}.hidden{display:none}.msg{margin:10px 0;color:#b91c1c;font-size:14px}.ok{color:#15803d}.pill{display:inline-block;background:#dcfce7;color:#166534;border-radius:99px;padding:4px 9px;font-size:12px}@media(max-width:680px){.grid{grid-template-columns:1fr}.top{align-items:flex-start;gap:12px}}
</style></head><body><main class="wrap">
<header class="top"><div><h1>Resource Management</h1><div class="muted">Zero Trust · Admin Dashboard</div></div><button id="logout" class="secondary hidden" onclick="logout()">Log out</button></header>
<section id="login" class="card"><h2>Administrator login</h2><form onsubmit="login(event)"><label>Username</label><input id="username" autocomplete="username" required><label>Password</label><input id="password" type="password" autocomplete="current-password" required><button>Sign in</button><div id="loginMsg" class="msg"></div></form></section>
<section id="app" class="hidden">
<div class="card"><h2>Register a Resource</h2><form onsubmit="addResource(event)"><div class="grid"><div><label>Resource ID (must match Blockchain Resource ID)</label><input id="resourceId" placeholder="doc-001" pattern="[A-Za-z0-9][A-Za-z0-9._-]{0,99}" required></div><div><label>Resource Name</label><input id="name" placeholder="Document Service" required maxlength="120"></div><div><label>Service URL</label><input id="endpoint" placeholder="http://resource:8081" type="url" required></div><div><label>Base Path</label><input id="basePath" placeholder="/documents/doc-001" required></div></div><button>Register Resource</button><div id="formMsg" class="msg"></div></form></div>
<div class="card"><div class="top"><div><h2>Registered Resources</h2><div class="muted">Resource Registry is independent from Blockchain registration.</div></div><button class="secondary" onclick="loadResources()">Refresh</button></div><div style="overflow-x:auto"><table><thead><tr><th>Resource ID</th><th>Name</th><th>Service URL</th><th>Base Path</th><th>Created</th></tr></thead><tbody id="rows"></tbody></table></div><div id="empty" class="muted">No resources registered yet.</div></div>
</section></main><script>
async function api(url,options={}){const response=await fetch(url,{...options,headers:{'Content-Type':'application/json',...(options.headers||{})}});let body={};try{body=await response.json()}catch(_){}if(!response.ok)throw new Error(body.error||'Request failed');return body}
function showApp(){document.getElementById('login').classList.add('hidden');document.getElementById('app').classList.remove('hidden');document.getElementById('logout').classList.remove('hidden');loadResources()}
async function login(e){e.preventDefault();const msg=document.getElementById('loginMsg');msg.textContent='';try{await api('/admin/api/login',{method:'POST',body:JSON.stringify({username:document.getElementById('username').value,password:document.getElementById('password').value})});showApp()}catch(err){msg.textContent=err.message}}
async function logout(){try{await api('/admin/api/logout',{method:'POST'})}finally{document.getElementById('app').classList.add('hidden');document.getElementById('logout').classList.add('hidden');document.getElementById('login').classList.remove('hidden')}}
async function loadResources(){const rows=document.getElementById('rows');rows.innerHTML='';try{const result=await api('/admin/api/resources');const items=result.data||[];document.getElementById('empty').style.display=items.length?'none':'block';for(const item of items){const tr=document.createElement('tr');for(const value of [item.resource_id,item.name,item.endpoint,item.base_path,new Date(item.created_at).toLocaleString()]){const td=document.createElement('td');td.textContent=value;tr.appendChild(td)}rows.appendChild(tr)}}catch(err){if(err.message==='admin login required'){document.getElementById('app').classList.add('hidden');document.getElementById('login').classList.remove('hidden')}else{document.getElementById('empty').textContent=err.message}}}
async function addResource(e){e.preventDefault();const msg=document.getElementById('formMsg');msg.className='msg';msg.textContent='';const payload={resource_id:document.getElementById('resourceId').value.trim(),name:document.getElementById('name').value.trim(),endpoint:document.getElementById('endpoint').value.trim(),base_path:document.getElementById('basePath').value.trim()};try{await api('/admin/api/resources',{method:'POST',body:JSON.stringify(payload)});msg.className='msg ok';msg.textContent='Resource registered successfully';e.target.reset();await loadResources()}catch(err){msg.textContent=err.message}}
(async()=>{try{await api('/admin/api/resources');showApp()}catch(_){}})();
</script></body></html>`
