package model

// ObjectStoreConfig 对象存储配置（zws_object_store_config，单行 id=1）。
type ObjectStoreConfig struct {
	ID         int64  `gorm:"column:id;primaryKey" json:"id"`
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	Provider   string `gorm:"column:provider;size:32" json:"provider"`
	Endpoint   string `gorm:"column:endpoint;size:255" json:"endpoint"`
	Region     string `gorm:"column:region;size:64" json:"region"`
	Bucket     string `gorm:"column:bucket;size:128" json:"bucket"`
	AccessKey  string `gorm:"column:access_key;size:128" json:"accessKey"`
	SecretKey  string `gorm:"column:secret_key;size:256" json:"-"`
	UseSSL     bool   `gorm:"column:use_ssl" json:"useSSL"`
	PathStyle  bool   `gorm:"column:path_style" json:"pathStyle"`
	PublicBase string `gorm:"column:public_base;size:255" json:"publicBase"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (ObjectStoreConfig) TableName() string { return "zws_object_store_config" }

// MQTTConfig 消息队列配置（zws_mqtt_config，单行 id=1）。
type MQTTConfig struct {
	ID             int64  `gorm:"column:id;primaryKey" json:"id"`
	Enabled        bool   `gorm:"column:enabled" json:"enabled"`
	Broker         string `gorm:"column:broker;size:255" json:"broker"`
	ClientIDPrefix string `gorm:"column:client_id_prefix;size:64" json:"clientIdPrefix"`
	Username       string `gorm:"column:username;size:128" json:"username"`
	Password       string `gorm:"column:password;size:256" json:"-"`
	TopicPrefix    string `gorm:"column:topic_prefix;size:128" json:"topicPrefix"`
	QoS            int    `gorm:"column:qos" json:"qos"`
	KeepAliveSec   int    `gorm:"column:keepalive_sec" json:"keepAliveSec"`
	TLSEnabled     bool   `gorm:"column:tls_enabled" json:"tlsEnabled"`
	CACert         string `gorm:"column:ca_cert;type:text" json:"caCert"`
	ClientCert     string `gorm:"column:client_cert;type:text" json:"clientCert"`
	ClientKey      string `gorm:"column:client_key;type:text" json:"clientKey"`
	CreateTime     string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime     string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (MQTTConfig) TableName() string { return "zws_mqtt_config" }
