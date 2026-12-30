package proxy

import (
	"EZ-Encrypt-Middleware/config"
	"EZ-Encrypt-Middleware/utils"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ProxyHandler handles incoming requests and forwards them to the backend API
func ProxyHandler(c *gin.Context) {
	fullPath := c.Request.URL.Path

	encodedPath := strings.TrimPrefix(fullPath, "/")

	iv := c.GetHeader("X-IV")
	if len(c.Request.Header.Values("X-IV")) != 1 || len(iv) != 16 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少X-IV请求头"})
		return
	}

	encryptedPath, err := base64.URLEncoding.DecodeString(encodedPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的Base64编码路径"})
		return
	}

	decryptedPath := utils.Decryption(string(encryptedPath), iv)

	backendURL := strings.TrimRight(config.AppConfig.BackendAPIURL, "/")

	if !strings.HasPrefix(decryptedPath, "/") || strings.HasPrefix(decryptedPath, "//") {
		c.AbortWithStatus(400)
		return
	}
	var targetURL string
	subPrefix := config.AppConfig.SubscriptionPrefix
	if os.Getenv("ACCESS_PANEL") == "ssp" {
		if c.Request.URL.RawQuery != "" {
			c.AbortWithStatus(400)
			return
		}
		targetURL = backendURL + decryptedPath
	} else if subPrefix != "" && strings.HasPrefix(decryptedPath, subPrefix+"/") {
		// 订阅请求：去掉标记前缀，直接转发（不拼 API_PREFIX）
		realPath := strings.TrimPrefix(decryptedPath, subPrefix)
		targetURL = backendURL + realPath
	} else if (os.Getenv("ACCESS_PANEL") == "v3" || os.Getenv("ACCESS_PANEL") == "xb") && strings.HasPrefix(decryptedPath, config.AppConfig.ApiPrefix+"/") {
		targetURL = backendURL + decryptedPath
	} else {
		// 普通 API 请求：拼上可配置的 API 前缀
		targetURL = backendURL + config.AppConfig.ApiPrefix + decryptedPath
	}

	target, err := url.Parse(targetURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无效的目标URL"})
		return
	}

	if (os.Getenv("ACCESS_PANEL") == "v3" || os.Getenv("ACCESS_PANEL") == "xb") && c.Request.URL.RawQuery != "" {
		if target.RawQuery != "" {
			c.AbortWithStatus(400)
			return
		}
		target.RawQuery = c.Request.URL.RawQuery
	}
	timeout := 30 * time.Second
	if config.AppConfig.RequestTimeout != "" {
		if t, err := time.ParseDuration(config.AppConfig.RequestTimeout + "ms"); err == nil {
			timeout = t
		}
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
	defer cancel()
	Forward(c.Writer, c.Request.WithContext(ctx), target, true, transport)
}
