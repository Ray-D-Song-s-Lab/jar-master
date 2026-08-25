package rabbitmqutil

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"jarmaster-go/util/configutil"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout = 10 * time.Second
	probeTimeout   = 3 * time.Second
	// maxMessageBytes caps the payload size returned by message previews so a
	// single oversized message cannot flood the browser.
	maxMessageBytes = 50000
)

// Object is a loosely typed management API entity. The management API exposes
// a large and version-dependent field set, so entities are passed through to
// the frontend untouched instead of being re-modelled in Go.
type Object = map[string]any

// managementError carries the error payload returned by the management API.
type managementError struct {
	Error  string `json:"error"`
	Reason string `json:"reason"`
}

func request(method, path string, body any, out any, timeout time.Duration) error {
	cfg := configutil.GetRabbitMQConfig()

	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("构造请求失败: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}

	req, err := http.NewRequest(method, cfg.ManagementBaseURL()+path, payload)
	if err != nil {
		return fmt.Errorf("构造请求失败: %w", err)
	}
	req.SetBasicAuth(cfg.User, cfg.Password)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 RabbitMQ 管理接口（%s），请确认 rabbitmq_management 插件已启用且端口可访问",
			cfg.ManagementBaseURL())
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取管理接口响应失败: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(resp.StatusCode, data)
	}

	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("解析管理接口响应失败: %w", err)
	}
	return nil
}

func statusError(status int, data []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("管理接口认证失败，请检查用户名和密码")
	case http.StatusForbidden:
		return fmt.Errorf("当前账号无权访问该资源，请检查用户权限与虚拟主机授权")
	case http.StatusNotFound:
		return fmt.Errorf("目标对象不存在")
	}
	var detail managementError
	if err := json.Unmarshal(data, &detail); err == nil {
		if detail.Reason != "" {
			return fmt.Errorf("管理接口返回错误（%d）: %s", status, detail.Reason)
		}
		if detail.Error != "" {
			return fmt.Errorf("管理接口返回错误（%d）: %s", status, detail.Error)
		}
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return fmt.Errorf("管理接口返回错误（%d）", status)
	}
	return fmt.Errorf("管理接口返回错误（%d）: %s", status, text)
}

// escape encodes a single path segment. The default virtual host "/" must be
// sent as %2F, which url.PathEscape produces.
func escape(segment string) string {
	return url.PathEscape(segment)
}

func vhostOr(vhost string) string {
	if vhost == "" {
		return configutil.GetRabbitMQConfig().VHostOrDefault()
	}
	return vhost
}

// CheckManagement reports whether the management HTTP API is reachable and
// the configured credentials are accepted.
func CheckManagement() bool {
	var out Object
	return request(http.MethodGet, "/api/overview", nil, &out, probeTimeout) == nil
}

// Overview returns broker-wide statistics.
func Overview() (Object, error) {
	var out Object
	err := request(http.MethodGet, "/api/overview", nil, &out, defaultTimeout)
	return out, err
}

// Nodes returns the cluster nodes.
func Nodes() ([]Object, error) {
	var out []Object
	err := request(http.MethodGet, "/api/nodes", nil, &out, defaultTimeout)
	return out, err
}

// VHosts returns the virtual hosts visible to the configured user.
func VHosts() ([]Object, error) {
	var out []Object
	err := request(http.MethodGet, "/api/vhosts", nil, &out, defaultTimeout)
	return out, err
}

// CreateVHost creates a virtual host. Creating an existing virtual host with
// the same metadata is idempotent on the broker side.
func CreateVHost(name, description string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("虚拟主机名称不能为空")
	}
	body := Object{
		"description": strings.TrimSpace(description),
		"tags":        "",
	}
	return request(http.MethodPut, "/api/vhosts/"+escape(name), body, nil, defaultTimeout)
}

// DeleteVHost removes a virtual host. The default virtual host is kept as a
// safety boundary because the application and RabbitMQ clients commonly use
// it as their fallback connection target.
func DeleteVHost(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("虚拟主机名称不能为空")
	}
	if name == "/" {
		return fmt.Errorf("默认虚拟主机 / 不允许删除")
	}
	return request(http.MethodDelete, "/api/vhosts/"+escape(name), nil, nil, defaultTimeout)
}

// Queues lists the queues of a virtual host.
func Queues(vhost string) ([]Object, error) {
	var out []Object
	err := request(http.MethodGet, "/api/queues/"+escape(vhostOr(vhost)), nil, &out, defaultTimeout)
	return out, err
}

// Queue returns the detail of a single queue.
func Queue(vhost, name string) (Object, error) {
	var out Object
	err := request(http.MethodGet, "/api/queues/"+escape(vhostOr(vhost))+"/"+escape(name), nil, &out, defaultTimeout)
	return out, err
}

// CreateQueue declares a queue. Declaring an existing queue with identical
// properties is idempotent on the broker side.
func CreateQueue(vhost, name string, durable, autoDelete bool, arguments Object) error {
	if arguments == nil {
		arguments = Object{}
	}
	body := Object{
		"durable":     durable,
		"auto_delete": autoDelete,
		"arguments":   arguments,
	}
	return request(http.MethodPut, "/api/queues/"+escape(vhostOr(vhost))+"/"+escape(name), body, nil, defaultTimeout)
}

// DeleteQueue removes a queue and all of its messages.
func DeleteQueue(vhost, name string) error {
	return request(http.MethodDelete, "/api/queues/"+escape(vhostOr(vhost))+"/"+escape(name), nil, nil, defaultTimeout)
}

// PurgeQueue drops every message in a queue but keeps the queue itself.
func PurgeQueue(vhost, name string) error {
	return request(http.MethodDelete, "/api/queues/"+escape(vhostOr(vhost))+"/"+escape(name)+"/contents", nil, nil, defaultTimeout)
}

// GetMessages previews messages without consuming them: ack_requeue_true puts
// every fetched message back onto the queue.
func GetMessages(vhost, name string, count int) ([]Object, error) {
	if count <= 0 {
		count = 10
	}
	body := Object{
		"count":    count,
		"ackmode":  "ack_requeue_true",
		"encoding": "auto",
		"truncate": maxMessageBytes,
	}
	var out []Object
	err := request(http.MethodPost, "/api/queues/"+escape(vhostOr(vhost))+"/"+escape(name)+"/get", body, &out, defaultTimeout)
	return out, err
}

// Exchanges lists the exchanges of a virtual host.
func Exchanges(vhost string) ([]Object, error) {
	var out []Object
	err := request(http.MethodGet, "/api/exchanges/"+escape(vhostOr(vhost)), nil, &out, defaultTimeout)
	return out, err
}

// CreateExchange declares an exchange.
func CreateExchange(vhost, name, exchangeType string, durable, autoDelete, internal bool, arguments Object) error {
	if arguments == nil {
		arguments = Object{}
	}
	if exchangeType == "" {
		exchangeType = "direct"
	}
	body := Object{
		"type":        exchangeType,
		"durable":     durable,
		"auto_delete": autoDelete,
		"internal":    internal,
		"arguments":   arguments,
	}
	return request(http.MethodPut, "/api/exchanges/"+escape(vhostOr(vhost))+"/"+escape(name), body, nil, defaultTimeout)
}

// DeleteExchange removes an exchange.
func DeleteExchange(vhost, name string) error {
	return request(http.MethodDelete, "/api/exchanges/"+escape(vhostOr(vhost))+"/"+escape(name), nil, nil, defaultTimeout)
}

// Publish sends a message through an exchange. An empty exchange name targets
// the default exchange, which routes by queue name. The returned flag reports
// whether the message reached at least one queue.
func Publish(vhost, exchange, routingKey, payload string, properties Object) (bool, error) {
	if properties == nil {
		properties = Object{}
	}
	body := Object{
		"properties":       properties,
		"routing_key":      routingKey,
		"payload":          payload,
		"payload_encoding": "string",
	}
	var out struct {
		Routed bool `json:"routed"`
	}
	path := "/api/exchanges/" + escape(vhostOr(vhost)) + "/" + escape(exchange) + "/publish"
	err := request(http.MethodPost, path, body, &out, defaultTimeout)
	return out.Routed, err
}

// Bindings lists every binding of a virtual host.
func Bindings(vhost string) ([]Object, error) {
	var out []Object
	err := request(http.MethodGet, "/api/bindings/"+escape(vhostOr(vhost)), nil, &out, defaultTimeout)
	return out, err
}

// bindingPath builds the binding collection path for a source exchange and a
// destination that is either a queue ("queue") or another exchange.
func bindingPath(vhost, source, destination, destinationType string) string {
	kind := "q"
	if destinationType == "exchange" {
		kind = "e"
	}
	return "/api/bindings/" + escape(vhostOr(vhost)) +
		"/e/" + escape(source) +
		"/" + kind + "/" + escape(destination)
}

// CreateBinding binds an exchange to a queue or to another exchange.
func CreateBinding(vhost, source, destination, destinationType, routingKey string, arguments Object) error {
	if arguments == nil {
		arguments = Object{}
	}
	body := Object{
		"routing_key": routingKey,
		"arguments":   arguments,
	}
	return request(http.MethodPost, bindingPath(vhost, source, destination, destinationType), body, nil, defaultTimeout)
}

// DeleteBinding removes a binding. propertiesKey identifies the binding among
// several bindings sharing the same source and destination; the management API
// reports it as "properties_key" and uses "~" for the empty routing key.
func DeleteBinding(vhost, source, destination, destinationType, propertiesKey string) error {
	if propertiesKey == "" {
		propertiesKey = "~"
	}
	path := bindingPath(vhost, source, destination, destinationType) + "/" + escape(propertiesKey)
	return request(http.MethodDelete, path, nil, nil, defaultTimeout)
}
