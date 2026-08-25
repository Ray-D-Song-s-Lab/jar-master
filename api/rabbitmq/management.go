package rabbitmq

import (
	"jarmaster-go/api/common"
	"jarmaster-go/util/configutil"
	"jarmaster-go/util/rabbitmqutil"
	"jarmaster-go/util/resultutil"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ensureManagement guards every management endpoint: the feature must be
// enabled and the management HTTP API must answer with the stored credentials.
func ensureManagement(c *gin.Context) bool {
	cfg := configutil.GetRabbitMQConfig()
	if !cfg.Open {
		resultutil.ErrorResultWithMsg("rabbitmq 管理未开启").WriteJSON(c)
		return false
	}
	if !rabbitmqutil.CheckManagement() {
		resultutil.ErrorResultWithMsg("未连接到 RabbitMQ 管理接口，请检查管理端口与账号密码").WriteJSON(c)
		return false
	}
	return true
}

func getBool(paramMap map[string]any, key string) bool {
	if v, ok := paramMap[key].(bool); ok {
		return v
	}
	parsed, err := strconv.ParseBool(common.GetString(paramMap, key))
	return err == nil && parsed
}

func getInt(paramMap map[string]any, key string, fallback int) int {
	v, err := strconv.Atoi(common.GetString(paramMap, key))
	if err != nil {
		return fallback
	}
	return v
}

func getArguments(paramMap map[string]any, key string) rabbitmqutil.Object {
	if v, ok := paramMap[key].(map[string]any); ok {
		return v
	}
	return rabbitmqutil.Object{}
}

func getVHost(paramMap map[string]any) string {
	return strings.TrimSpace(common.GetString(paramMap, "vhost"))
}

// requireName reads a required non-empty parameter, writing an error response
// and returning false when it is missing.
func requireName(c *gin.Context, paramMap map[string]any, key string) (string, bool) {
	value := strings.TrimSpace(common.GetString(paramMap, key))
	if value == "" {
		resultutil.ErrorResultWithMsg("参数 " + key + " 不能为空").WriteJSON(c)
		return "", false
	}
	return value, true
}

func writeError(c *gin.Context, err error) {
	resultutil.ErrorResultWithMsg(err.Error()).WriteJSON(c)
}

// OverviewHandler POST /api/rabbitmq/overview
func OverviewHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	overview, err := rabbitmqutil.Overview()
	if err != nil {
		writeError(c, err)
		return
	}
	nodes, err := rabbitmqutil.Nodes()
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("overview", overview)
	result.Add("nodes", nodes)
	result.WriteJSON(c)
}

// VHostListHandler POST /api/rabbitmq/vhosts
func VHostListHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	rows, err := rabbitmqutil.VHosts()
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("rows", rows)
	result.Add("current", configutil.GetRabbitMQConfig().VHostOrDefault())
	result.WriteJSON(c)
}

// VHostSaveHandler POST /api/rabbitmq/vhosts/save
func VHostSaveHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	if err := rabbitmqutil.CreateVHost(name, common.GetString(paramMap, "description")); err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// VHostDeleteHandler POST /api/rabbitmq/vhosts/delete
func VHostDeleteHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	if err := rabbitmqutil.DeleteVHost(name); err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// QueueListHandler POST /api/rabbitmq/queues/list
func QueueListHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	rows, err := rabbitmqutil.Queues(getVHost(resultutil.GetParamMap(c)))
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("rows", rows)
	result.WriteJSON(c)
}

// QueueDetailHandler POST /api/rabbitmq/queues/detail
func QueueDetailHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	queue, err := rabbitmqutil.Queue(getVHost(paramMap), name)
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("obj", queue)
	result.WriteJSON(c)
}

// QueueSaveHandler POST /api/rabbitmq/queues/save
func QueueSaveHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	err := rabbitmqutil.CreateQueue(
		getVHost(paramMap), name,
		getBool(paramMap, "durable"),
		getBool(paramMap, "autoDelete"),
		getArguments(paramMap, "arguments"),
	)
	if err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// QueueDeleteHandler POST /api/rabbitmq/queues/delete
func QueueDeleteHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	if err := rabbitmqutil.DeleteQueue(getVHost(paramMap), name); err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// QueuePurgeHandler POST /api/rabbitmq/queues/purge
func QueuePurgeHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	if err := rabbitmqutil.PurgeQueue(getVHost(paramMap), name); err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// QueueMessagesHandler POST /api/rabbitmq/queues/messages previews messages
// without consuming them.
func QueueMessagesHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	count := getInt(paramMap, "count", 10)
	if count > 100 {
		count = 100
	}
	rows, err := rabbitmqutil.GetMessages(getVHost(paramMap), name, count)
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("rows", rows)
	result.WriteJSON(c)
}

// ExchangeListHandler POST /api/rabbitmq/exchanges/list
func ExchangeListHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	rows, err := rabbitmqutil.Exchanges(getVHost(resultutil.GetParamMap(c)))
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("rows", rows)
	result.WriteJSON(c)
}

// ExchangeSaveHandler POST /api/rabbitmq/exchanges/save
func ExchangeSaveHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	err := rabbitmqutil.CreateExchange(
		getVHost(paramMap), name,
		strings.TrimSpace(common.GetString(paramMap, "type")),
		getBool(paramMap, "durable"),
		getBool(paramMap, "autoDelete"),
		getBool(paramMap, "internal"),
		getArguments(paramMap, "arguments"),
	)
	if err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ExchangeDeleteHandler POST /api/rabbitmq/exchanges/delete
func ExchangeDeleteHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	name, ok := requireName(c, paramMap, "name")
	if !ok {
		return
	}
	if err := rabbitmqutil.DeleteExchange(getVHost(paramMap), name); err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// ExchangePublishHandler POST /api/rabbitmq/exchanges/publish. An empty
// exchange name is valid: it targets the default exchange.
func ExchangePublishHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	routed, err := rabbitmqutil.Publish(
		getVHost(paramMap),
		common.GetString(paramMap, "exchange"),
		common.GetString(paramMap, "routingKey"),
		common.GetString(paramMap, "payload"),
		getArguments(paramMap, "properties"),
	)
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("routed", routed)
	result.WriteJSON(c)
}

// BindingListHandler POST /api/rabbitmq/bindings/list
func BindingListHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	rows, err := rabbitmqutil.Bindings(getVHost(resultutil.GetParamMap(c)))
	if err != nil {
		writeError(c, err)
		return
	}
	result := resultutil.OkResult()
	result.Add("rows", rows)
	result.WriteJSON(c)
}

// BindingSaveHandler POST /api/rabbitmq/bindings/save
func BindingSaveHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	source, ok := requireName(c, paramMap, "source")
	if !ok {
		return
	}
	destination, ok := requireName(c, paramMap, "destination")
	if !ok {
		return
	}
	err := rabbitmqutil.CreateBinding(
		getVHost(paramMap), source, destination,
		strings.TrimSpace(common.GetString(paramMap, "destinationType")),
		common.GetString(paramMap, "routingKey"),
		getArguments(paramMap, "arguments"),
	)
	if err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}

// BindingDeleteHandler POST /api/rabbitmq/bindings/delete
func BindingDeleteHandler(c *gin.Context) {
	if !ensureManagement(c) {
		return
	}
	paramMap := resultutil.GetParamMap(c)
	source, ok := requireName(c, paramMap, "source")
	if !ok {
		return
	}
	destination, ok := requireName(c, paramMap, "destination")
	if !ok {
		return
	}
	err := rabbitmqutil.DeleteBinding(
		getVHost(paramMap), source, destination,
		strings.TrimSpace(common.GetString(paramMap, "destinationType")),
		common.GetString(paramMap, "propertiesKey"),
	)
	if err != nil {
		writeError(c, err)
		return
	}
	resultutil.OkResult().WriteJSON(c)
}
