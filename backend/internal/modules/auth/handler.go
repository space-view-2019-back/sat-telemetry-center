package auth

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
	"sat-telemetry-eval/backend/internal/shared/response"
)

// Handler 认证 HTTP 处理。
type Handler struct {
	svc *Service
}

// NewHandler 构造 Handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register 挂载路由。
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET("/auth/captcha", h.Captcha)
	g.POST("/auth/login", h.LoginByPassword)
	g.POST("/auth/guest", h.LoginAsGuest)
	g.GET("/auth/dingtalk/url", h.DingTalkURL)
	// 内嵌二维码：登录页拿一次性 scene + qr_url，前端用 qrcode 库渲染。
	g.GET("/auth/dingtalk/qrcode", h.DingTalkQRCode)
	// 登录页轮询扫码结果（场景过期/未扫/成功/失败）。
	g.GET("/auth/dingtalk/poll", h.DingTalkPoll)
	// 钉钉 OAuth 回调入口（POST，老接口，前端拿 code/state 换 token）。
	g.POST("/auth/dingtalk/callback", h.DingTalkCallback)
	// 内嵌二维码中转页：钉钉 302 回到后端此地址（GET），渲染一个自动 POST
	// /auth/dingtalk/callback 的 HTML，登录页通过 poll 拿结果。
	g.GET("/auth/dingtalk/redirect", h.DingTalkRedirect)
}

// Captcha 生成图形验证码。
func (h *Handler) Captcha(c *gin.Context) {
	resp, err := h.svc.IssueCaptcha(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
		return
	}
	response.OK(c, resp)
}

// LoginByPassword 账号密码登录。
func (h *Handler) LoginByPassword(c *gin.Context) {
	var req PasswordLoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.LoginByPassword(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// LoginAsGuest 游客登录。
func (h *Handler) LoginAsGuest(c *gin.Context) {
	resp, err := h.svc.LoginAsGuest(c.Request.Context(), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// DingTalkURL 返回授权地址。
func (h *Handler) DingTalkURL(c *gin.Context) {
	resp, err := h.svc.DingTalkURL()
	if err != nil {
		if err == ErrDingTalkNotConfigured {
			response.Fail(c, http.StatusServiceUnavailable, int(apperrors.CodeInternal), "钉钉服务未配置")
			return
		}
		response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
		return
	}
	response.OK(c, resp)
}

// DingTalkCallback 钉钉 OAuth 回调。
func (h *Handler) DingTalkCallback(c *gin.Context) {
	var req DingTalkCallbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.LoginByDingTalk(c.Request.Context(), req, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// DingTalkQRCode 生成内嵌二维码场景。
func (h *Handler) DingTalkQRCode(c *gin.Context) {
	redirect := c.Query("redirect")
	resp, err := h.svc.DingTalkQRCode(c.Request.Context(), redirect)
	if err != nil {
		if err == ErrDingTalkNotConfigured {
			response.Fail(c, http.StatusServiceUnavailable, int(apperrors.CodeInternal), "钉钉服务未配置")
			return
		}
		response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
		return
	}
	response.OK(c, resp)
}

// DingTalkPoll 轮询扫码结果。
func (h *Handler) DingTalkPoll(c *gin.Context) {
	scene := c.Query("scene")
	resp, err := h.svc.DingTalkPoll(c.Request.Context(), scene)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// DingTalkRedirect 钉钉 OAuth 中转页（GET）。
//
// 钉钉授权后 302 回到本接口，渲染一段 HTML 自动 POST /auth/dingtalk/callback，
// 把登录结果写入 Redis（sat:dt:result:<scene>），由登录页通过 /poll 拉取。
//
// 兼容新旧 OAuth 流程的回调参数：
//   - 新流程（login.dingtalk.com/oauth2/auth）：?authCode=...&state=...
//   - 旧流程（sns_authorize）：              ?code=...&state=...
// 可选 query：scene 由 DingTalkQRCode 生成 redirect_uri 时附上，用于回调时关联场景。
func (h *Handler) DingTalkRedirect(c *gin.Context) {
	authCode := c.Query("authCode")
	if authCode == "" {
		authCode = c.Query("code")
	}
	state := c.Query("state")
	scene := c.Query("scene")
	if authCode == "" {
		c.String(http.StatusBadRequest, "missing authCode")
		return
	}
	// 把 authCode / state / scene 投递给后端 callback 换 token，
	// 结果会写入 Redis（sat:dt:result:<scene>），登录页通过 /poll 拉取。
	html := `<!doctype html><html><head><meta charset="utf-8"><title>钉钉登录中转</title></head><body>
<p>正在完成钉钉登录...</p>
<script>
(function(){
  var body = JSON.stringify({
    auth_code: ` + quote(authCode) + `,
    code: ` + quote(authCode) + `,
    state: ` + quote(state) + `,
    scene: ` + quote(scene) + `
  });
  fetch('/api/v1/auth/dingtalk/callback', {method:'POST', headers:{'Content-Type':'application/json'}, body: body, credentials:'include'})
    .then(function(r){ return r.json(); })
    .then(function(j){
      if(j && j.code === 0 && j.data && j.data.token){
        document.body.innerHTML = '<p style="font-family:sans-serif">登录成功，可关闭此页面。</p>';
        try { window.close(); } catch(e){ setTimeout(function(){ history.back(); }, 500); }
      } else {
        document.body.innerHTML = '<p style="color:#c00;font-family:sans-serif">登录失败：'+(j&&j.message?j.message:'unknown')+'</p>';
      }
    })
    .catch(function(e){
      document.body.innerHTML = '<p style="color:#c00;font-family:sans-serif">登录失败：'+e+'</p>';
    });
})();
</script>
</body></html>`
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, html)
}

// quote 把字符串安全地嵌入到 JS 字面量。
func quote(s string) string {
	if s == "" {
		return `""`
	}
	// 最简转义：\ / " / 控制字符
	out := `"`
	for _, r := range s {
		switch r {
		case '\\':
			out += `\\`
		case '"':
			out += `\"`
		case '\n':
			out += `\n`
		case '\r':
			out += `\r`
		case '\t':
			out += `\t`
		default:
			if r < 0x20 {
				continue
			}
			out += string(r)
		}
	}
	return out + `"`
}

// Me 返回当前登录用户。
func (h *Handler) Me(c *gin.Context) {
	uidStr, _ := c.Get(CtxUserID)
	uid, err := strconv.ParseInt(toString(uidStr), 10, 64)
	if err != nil {
		response.Fail(c, http.StatusUnauthorized, int(apperrors.CodeUnauthorized), "invalid uid")
		return
	}
	me, err := h.svc.Me(c.Request.Context(), uid)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, me)
}

// RegisterProtected 挂载需要登录的路由（由调用方注册中间件）。
//
// 注意：admin 限定的接口（用户日志）通过 RegisterAdmin 单独挂载，避免
// 非 admin 路径误用同一路由组。
func (h *Handler) RegisterProtected(g *gin.RouterGroup) {
	g.GET("/auth/me", h.Me)
	g.POST("/auth/change-password", h.ChangeMyPassword)
	g.POST("/auth/logout", h.Logout)
}

// RegisterAdmin 挂载仅 admin 可访问的路由；调用方须先挂 RequireRole("admin")。
func (h *Handler) RegisterAdmin(g *gin.RouterGroup) {
	g.GET("/auth/login-logs", h.ListLoginLogs)
}

// ChangeMyPassword POST /auth/change-password 修改自己的密码。
func (h *Handler) ChangeMyPassword(c *gin.Context) {
	uidStr, _ := c.Get(CtxUserID)
	uid, err := strconv.ParseInt(toString(uidStr), 10, 64)
	if err != nil || uid <= 0 {
		response.Fail(c, http.StatusUnauthorized, int(apperrors.CodeUnauthorized), "invalid uid")
		return
	}
	var req ChangeMyPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	if err := h.svc.ChangeMyPassword(c.Request.Context(), uid, req); err != nil {
		if appErr := ChangePasswordError(err); appErr != nil {
			writeAuthError(c, appErr)
			return
		}
		writeAuthError(c, err)
		return
	}
	response.OK(c, gin.H{})
}

// Logout POST /auth/logout 用户退出登录。
//
// 当前实现：JWT 是无状态的，后端仅返回成功；前端清除 sat_token / sat_user 即可。
// 如需服务端可吊销，可把 token_version 写入 Redis 黑名单或在 users 表加 token_version
// 校验（本服务已在 JWT 里带 token_version，前端登出后即无法续签新 token）。
func (h *Handler) Logout(c *gin.Context) {
	response.OK(c, gin.H{})
}

// ListLoginLogs GET /auth/login-logs
//
// admin 限定：分页 + 过滤查询登录日志，供「系统管理 -> 用户日志」使用。
// 入参：username (模糊) / login_type / status / from / to / page / page_size。
func (h *Handler) ListLoginLogs(c *gin.Context) {
	var req ListLoginLogsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, http.StatusBadRequest, int(apperrors.CodeInvalidArgument), err.Error())
		return
	}
	resp, err := h.svc.ListLoginLogs(c.Request.Context(), req)
	if err != nil {
		writeAuthError(c, err)
		return
	}
	response.OK(c, resp)
}

// writeAuthError 将 AppError 映射为 HTTP 状态码。
func writeAuthError(c *gin.Context, err error) {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		httpStatus := http.StatusBadRequest
		switch appErr.Code {
		case apperrors.CodeUnauthorized:
			httpStatus = http.StatusUnauthorized
		case apperrors.CodeForbidden:
			httpStatus = http.StatusForbidden
		case apperrors.CodeNotFound:
			httpStatus = http.StatusNotFound
		case apperrors.CodeConflict:
			httpStatus = http.StatusConflict
		case apperrors.CodeInvalidArgument:
			httpStatus = http.StatusBadRequest
		case apperrors.CodeInternal:
			httpStatus = http.StatusInternalServerError
		}
		response.Fail(c, httpStatus, int(appErr.Code), appErr.Message)
		return
	}
	response.Fail(c, http.StatusInternalServerError, int(apperrors.CodeInternal), err.Error())
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}