package proxymanager

import (
	"crypto/tls"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"

	dbproxy "jarmanage-go/db/proxy"
	"jarmanage-go/util/logutil"
)

// ProxyRoute 内存中的代理路由条目
type ProxyRoute struct {
	ProxyID           string
	ProxyName         string
	ProxyRoutePattern string // 如 /baidu/*
	ProxyTargetUrl    string // 如 https://www.baidu.com/
	ProxyRemark       string

	// 预建的 ReverseProxy（复用连接池，不每次new）
	reverseProxy *httputil.ReverseProxy
	// 匹配类型: "prefix" 或 "exact"
	matchType string
	// 匹配用的前缀（去掉 /*）
	prefix string
}

// ProxyManager 代理路由管理器（单例，并发安全）
type ProxyManager struct {
	mu     sync.RWMutex
	routes map[string]*ProxyRoute // key = ProxyID
}

var (
	instance *ProxyManager
	once     sync.Once
)

// GetManager 获取 ProxyManager 单例
func GetManager() *ProxyManager {
	once.Do(func() {
		instance = &ProxyManager{
			routes: make(map[string]*ProxyRoute),
		}
	})
	return instance
}

// buildReverseProxy 构建带连接池的 ReverseProxy
func buildReverseProxy(targetURL string) *httputil.ReverseProxy {
	target, err := url.Parse(targetURL)
	if err != nil {
		logutil.Error("ProxyManager: 解析目标URL失败: %s, err: %v", targetURL, err)
		return nil
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	// ★ 自定义 Transport：跳过TLS验证（支持自签证书）+ 连接池复用
	proxy.Transport = &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90, // 秒
	}

	// ★ 关键修复：自定义 Director，设置 req.Host
	// 默认 Director 只改 req.URL.Host，不改 req.Host（HTTP Host头）
	// 导致目标服务器（如百度）检测到Host不匹配返回403
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)  // 设置 Scheme, URL.Host
		req.Host = target.Host // ★ 修复Host头，否则百度等返回403
		req.Header.Set("X-Forwarded-Host", req.Header.Get("Host"))
		req.Header.Set("X-Real-IP", req.RemoteAddr)
	}

	// 错误回调
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		logutil.Error("ProxyManager: 代理请求失败 target=%s, err=%v", targetURL, err)
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte(`{"code":-1,"msg":"代理请求失败"}`))
	}

	return proxy
}

// addRoute 内部添加路由（未加锁，调用方负责）
func (pm *ProxyManager) addRoute(entity dbproxy.Proxy) {
	route := &ProxyRoute{
		ProxyID:           entity.ProxyID,
		ProxyName:         entity.ProxyName,
		ProxyRoutePattern: entity.ProxyRoutePattern,
		ProxyTargetUrl:    entity.ProxyTargetUrl,
		ProxyRemark:       entity.ProxyRemark,
	}

	if strings.HasSuffix(entity.ProxyRoutePattern, "/*") {
		route.matchType = "prefix"
		route.prefix = strings.TrimSuffix(entity.ProxyRoutePattern, "*")
	} else {
		route.matchType = "exact"
		route.prefix = entity.ProxyRoutePattern
	}

	rp := buildReverseProxy(entity.ProxyTargetUrl)
	if rp == nil {
		return
	}
	route.reverseProxy = rp
	pm.routes[entity.ProxyID] = route

	logutil.Info("ProxyManager: 添加路由 %s -> %s", entity.ProxyRoutePattern, entity.ProxyTargetUrl)
}

// removeRoute 内部删除路由（未加锁，调用方负责）
func (pm *ProxyManager) removeRoute(proxyID string) {
	if route, ok := pm.routes[proxyID]; ok {
		// 关闭空闲连接
		if t, ok := route.reverseProxy.Transport.(*http.Transport); ok {
			t.CloseIdleConnections()
		}
		logutil.Info("ProxyManager: 删除路由 %s", route.ProxyRoutePattern)
		delete(pm.routes, proxyID)
	}
}

// ==================== 对外 API ====================

// LoadAllFromDB 启动时从数据库全量加载所有代理路由
func (pm *ProxyManager) Init() error {
	entities, err := dbproxy.SelectList("1=1")
	if err != nil {
		return err
	}

	pm.mu.Lock()
	defer pm.mu.Unlock()

	// 清空旧路由
	for id := range pm.routes {
		pm.removeRoute(id)
	}

	for _, entity := range entities {
		pm.addRoute(entity)
	}

	logutil.Info("ProxyManager: 从数据库加载了 %d 条代理路由", len(entities))
	return nil
}

// OnInsert 插入代理规则时调用 — 热加载，立即生效
func OnInsert(entity dbproxy.Proxy) {
	pm := GetManager()
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.addRoute(entity)
}

// OnUpdate 更新代理规则时调用 — 热加载，立即生效
func OnUpdate(entity dbproxy.Proxy) {
	pm := GetManager()
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.removeRoute(entity.ProxyID)
	pm.addRoute(entity)
}

// OnDelete 删除代理规则时调用 — 热加载，立即生效
func OnDelete(proxyID string) {
	pm := GetManager()
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.removeRoute(proxyID)
}

// MatchAndProxy 匹配并执行代理（请求入口，读锁，零DB查询）
// 返回 false 表示未匹配到任何路由
func (pm *ProxyManager) MatchAndProxy(w http.ResponseWriter, r *http.Request, proxyPath string) bool {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	var bestMatch *ProxyRoute
	bestPrefixLen := 0

	for _, route := range pm.routes {
		switch route.matchType {
		case "exact":
			if proxyPath == route.prefix {
				bestMatch = route
				break // 精确匹配优先级最高
			}
		case "prefix":
			// 最长前缀匹配（若同时有 /api/ 和 /api/user/ 的规则，选更长的）
			if strings.HasPrefix(proxyPath, route.prefix) && len(route.prefix) > bestPrefixLen {
				bestMatch = route
				bestPrefixLen = len(route.prefix)
			}
		}
	}

	if bestMatch == nil {
		return false
	}

	// 路径改写：去掉匹配到的前缀
	r.URL.Path = "/" + strings.TrimPrefix(proxyPath, bestMatch.prefix)

	bestMatch.reverseProxy.ServeHTTP(w, r)
	return true
}

// GetRouteCount 当前路由数量（调试用）
func (pm *ProxyManager) GetRouteCount() int {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return len(pm.routes)
}
