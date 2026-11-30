// Package infra 基础设施配置（切片 G，单行）：对象存储、消息队列（MQTT）。
// 为事件管道（图片归档、消息推送）提供配置；页面只做编辑与连通性检查。
package infra

// ObjectStoreConfig 对象存储配置。
type ObjectStoreConfig struct {
	ID         int64  `json:"id"`
	Enabled    bool   `json:"enabled"`
	Provider   string `json:"provider"`
	Endpoint   string `json:"endpoint"`
	Region     string `json:"region"`
	Bucket     string `json:"bucket"`
	AccessKey  string `json:"accessKey"`
	SecretKey  string `json:"-"`
	UseSSL     bool   `json:"useSSL"`
	PathStyle  bool   `json:"pathStyle"`
	PublicBase string `json:"publicBase"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// MQTTConfig 消息队列配置。
type MQTTConfig struct {
	ID             int64  `json:"id"`
	Enabled        bool   `json:"enabled"`
	Broker         string `json:"broker"`
	ClientIDPrefix string `json:"clientIdPrefix"`
	Username       string `json:"username"`
	Password       string `json:"-"`
	TopicPrefix    string `json:"topicPrefix"`
	QoS            int    `json:"qos"`
	KeepAliveSec   int    `json:"keepAliveSec"`
	TLSEnabled     bool   `json:"tlsEnabled"`
	CACert         string `json:"caCert"`
	ClientCert     string `json:"clientCert"`
	ClientKey      string `json:"clientKey"`
	CreateTime     string `json:"createTime"`
	UpdateTime     string `json:"updateTime"`
}

// DefaultObjectStore 未配置时的默认值。
func DefaultObjectStore() *ObjectStoreConfig {
	return &ObjectStoreConfig{ID: 1, Provider: "noop", PathStyle: true}
}

// DefaultMQTT 未配置时的默认值。
func DefaultMQTT() *MQTTConfig {
	return &MQTTConfig{
		ID: 1, ClientIDPrefix: "zws", TopicPrefix: "zws/events", QoS: 1, KeepAliveSec: 30,
	}
}

// Repository 配置仓储（单行，id=1）。
type Repository interface {
	// GetObjectStore 读取对象存储配置；不存在返回 (nil, nil)。
	GetObjectStore() (*ObjectStoreConfig, error)
	SaveObjectStore(c *ObjectStoreConfig) error

	// GetMQTT 读取 MQTT 配置；不存在返回 (nil, nil)。
	GetMQTT() (*MQTTConfig, error)
	SaveMQTT(c *MQTTConfig) error
}
