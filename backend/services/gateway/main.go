// API gateway: the single public entry point. It routes /api/v1/* to the
// owning microservice, applies CORS, per-IP rate limiting, rejects tokens of
// blocked users, hides internal endpoints and proxies WebSocket upgrades.
package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/cache"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/binisog/binstore/backend/pkg/server"
	"github.com/redis/go-redis/v9"
)

type route struct {
	prefix string
	proxy  *httputil.ReverseProxy
	name   string
}

func svcURL(env, def string) *url.URL {
	u, err := url.Parse(config.Get(env, def))
	if err != nil {
		server.Fatal("bad service url "+env, err)
	}
	return u
}

func main() {
	ctx, cancel := server.Context()
	defer cancel()
	cfg := config.Load("gateway")
	rdb, err := cache.Connect(ctx, cfg.RedisURL)
	if err != nil {
		server.Fatal("redis", err)
	}

	targets := map[string]*url.URL{
		"auth":         svcURL("AUTH_URL", "http://auth-service:8080"),
		"merchant":     svcURL("MERCHANT_URL", "http://merchant-service:8080"),
		"catalog":      svcURL("CATALOG_URL", "http://catalog-service:8080"),
		"order":        svcURL("ORDER_URL", "http://order-service:8080"),
		"payment":      svcURL("PAYMENT_URL", "http://payment-service:8080"),
		"delivery":     svcURL("DELIVERY_URL", "http://delivery-service:8080"),
		"notification": svcURL("NOTIFICATION_URL", "http://notification-service:8080"),
		"analytics":    svcURL("ANALYTICS_URL", "http://analytics-service:8080"),
		"media":        svcURL("MEDIA_URL", "http://media-service:8080"),
	}
	// Path prefix (after /api/v1) → owning service. Longest prefix wins.
	table := map[string]string{
		"/auth": "auth", "/users": "auth", "/admin/users": "auth",
		"/merchants": "merchant", "/admin/merchants": "merchant",
		"/categories": "catalog", "/stores": "catalog", "/products": "catalog", "/merchant/products": "catalog",
		"/merchant/inventory": "catalog", "/admin/categories": "catalog", "/admin/products": "catalog",
		"/cart": "order", "/orders": "order", "/coupons": "order", "/merchant/orders": "order", "/merchant/dashboard": "order",
		"/merchant/reports": "order", "/admin/orders": "order", "/admin/coupons": "order", "/admin/issues": "order", "/admin/ratings": "order",
		"/payments": "payment", "/payment-methods": "payment", "/merchant/earnings": "payment", "/merchant/payouts": "payment",
		"/admin/payments": "payment", "/admin/commissions": "payment", "/admin/payouts": "payment",
		"/drivers": "delivery", "/offers": "delivery", "/deliveries": "delivery", "/admin/drivers": "delivery", "/admin/deliveries": "delivery",
		"/notifications": "notification", "/devices": "notification", "/ws": "notification",
		"/admin/analytics": "analytics", "/admin/reports": "analytics",
		"/media": "media",
	}
	proxies := map[string]*httputil.ReverseProxy{}
	for name, u := range targets {
		p := httputil.NewSingleHostReverseProxy(u)
		p.FlushInterval = -1 // stream (CSV downloads, websockets)
		svcName := name
		p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			httpx.JSON(w, http.StatusBadGateway, map[string]any{"error": httpx.Err(502, "service_unavailable", svcName+" service is unavailable")})
		}
		proxies[name] = p
	}
	routes := make([]route, 0, len(table))
	for prefix, name := range table {
		routes = append(routes, route{prefix: prefix, proxy: proxies[name], name: name})
	}
	sort.Slice(routes, func(i, j int) bool { return len(routes[i].prefix) > len(routes[j].prefix) })

	limiter := &rateLimiter{rdb: rdb, perMin: config.Int("RATE_LIMIT_PER_MIN", 600), authPerMin: config.Int("AUTH_RATE_LIMIT_PER_MIN", 20)}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/v1")
		if strings.HasPrefix(p, "/internal") {
			httpx.JSON(w, 404, map[string]any{"error": httpx.NotFound("Not found")})
			return
		}
		if !limiter.allow(r.Context(), r, p) {
			w.Header().Set("Retry-After", "60")
			httpx.JSON(w, http.StatusTooManyRequests, map[string]any{"error": httpx.Err(429, "rate_limited", "Too many requests, slow down")})
			return
		}
		// Reject tokens of blocked accounts immediately (blocked users cannot use the app).
		if tok := auth.BearerToken(r); tok != "" {
			if c, err := auth.Parse(cfg.JWTSecret, tok); err == nil {
				if n, _ := rdb.Exists(r.Context(), cache.BlockedKey(c.Subject)).Result(); n > 0 {
					httpx.JSON(w, http.StatusForbidden, map[string]any{"error": httpx.Err(403, "account_blocked", "Your account has been blocked. Please contact support.")})
					return
				}
			}
		}
		for _, rt := range routes {
			if p == rt.prefix || strings.HasPrefix(p, rt.prefix+"/") || strings.HasPrefix(p, rt.prefix+"?") {
				r2 := r.Clone(r.Context())
				r2.URL.Path = p
				r2.URL.RawPath = ""
				r2.Header.Set("X-Forwarded-Prefix", "/api/v1")
				rt.proxy.ServeHTTP(w, r2)
				return
			}
		}
		httpx.JSON(w, 404, map[string]any{"error": httpx.NotFound("No route for " + p)})
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]string{"name": "BinStore API", "version": "v1"})
	})

	origins := strings.Split(config.Get("CORS_ORIGINS", "*"), ",")
	if err := server.Run(ctx, "gateway", cfg.Port, mux, httpx.CORS(origins)); err != nil {
		server.Fatal("gateway", err)
	}
}

// rateLimiter is a fixed-window limiter per client IP stored in Redis, shared by all gateway replicas.
type rateLimiter struct {
	rdb                *redis.Client
	perMin, authPerMin int
}

func clientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (l *rateLimiter) allow(ctx context.Context, r *http.Request, path string) bool {
	limit, bucket := l.perMin, "all"
	if strings.HasPrefix(path, "/auth/otp") || strings.HasPrefix(path, "/auth/pin") || strings.HasPrefix(path, "/auth/admin") {
		limit, bucket = l.authPerMin, "auth"
	}
	window := time.Now().Unix() / 60
	key := "rl:" + bucket + ":" + clientIP(r) + ":" + strconv.FormatInt(window, 10)
	pipe := l.rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 70*time.Second)
	if _, err := pipe.Exec(ctx); err != nil {
		return true // fail open if Redis is unavailable
	}
	return incr.Val() <= int64(limit)
}
