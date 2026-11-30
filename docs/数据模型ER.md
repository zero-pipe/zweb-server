# zws-web-base 数据模型 ER

> 本文件是数据库设计的**唯一权威（SSOT）**。改结构顺序：本文件 → `sql/init_zws_mysql.sql` → `internal/infrastructure/persistence/model/entity.go`。
>
> 当前阶段：**设备接入（gb28181 + onvif）——第 2 批设备/通道管理**。已落地：登录用户表 + A 物模型与接入切片 + B 能力体系 + G 国标 SIP 配置 + G 数据字典。后续批次按表逐步接入。

## 0. 总约定

- 表前缀统一 `zws_`。
- 主键 `id BIGINT AUTO_INCREMENT`。
- 时间字段一律 `VARCHAR(50)`，格式 `2006-01-02 15:04:05`（不私自改 DATETIME，全局性改动单独立项）。
- 字符集 `utf8mb4` / `utf8mb4_unicode_ci`；引擎 InnoDB。
- 软状态用 `TINYINT(1)`（如 `enabled`），不建 `is_deleted` 通用列，删除留待各业务切片按需设计。
- 禁止业务代码 `CREATE/ALTER TABLE`；建库唯一入口 `sql/init_zws_mysql.sql`。

## 1. 业务切片（新功能必须归入其一）

| 切片 | 状态 | 涉及表 |
|---|---|---|
| G 用户与配置 | **登录已实现**；国标 SIP 配置、数据字典、对象存储/MQTT 配置已建表 | `zws_user`、`zws_gb_sip_config`、`zws_dict_type`、`zws_dict_item`、`zws_object_store_config`、`zws_mqtt_config` |
| A 物模型与接入 | **本期实现（第 1 批）** | `zws_device`、`zws_access_binding`、`zws_channel`、`zws_device_ext`、`zws_channel_ext`、`zws_stream_profile` |
| B 能力体系 | **本期实现（第 1 批）** | `zws_protocol_operation`、`zws_capability` |
| C 目录与归属 | 待实现 | （后续登记） |
| D 事件与报警 | **表已建（批次 3 起写入）** | `zws_event_type`、`zws_event`、`zws_alarm`、`zws_event_source`、`zws_event_subscription` |
| E 媒体与存储 | 节点表本期实现（批次 5 预览前） | `zws_media_server`、`zws_storage_node`（其余媒体/存储表后续批次） |
| F 业务叠加 | 待实现 | （后续登记） |

## 2. 表定义

### 2.1 `zws_user` — 用户（切片 G）

| 字段 | 类型 | 说明 |
|---|---|---|
| id | BIGINT PK AI | 主键 |
| username | VARCHAR(64) UNIQUE | 登录名 |
| password | VARCHAR(100) | bcrypt 哈希（60 字节，留余量） |
| nickname | VARCHAR(64) | 昵称 |
| enabled | TINYINT(1) | 1 启用 / 0 禁用 |
| last_login | VARCHAR(50) | 最后登录时间 |
| create_time | VARCHAR(50) | 创建时间 |
| update_time | VARCHAR(50) | 更新时间 |

唯一约束：`uk_user_username(username)`。

种子：`admin / admin`（bcrypt cost=10）。重置密码：`go run ./cmd/hashpass <新密码>`。

### 2.2 A 切片：设备与接入（第 1 批）

**`zws_device` 设备**（物理资产，稳定信息）— 关键列：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | BIGINT PK AI | 主键 |
| internal_code | VARCHAR(32) UK | 平台内码 `D…`（对外身份/流名/事件） |
| gb_code | VARCHAR(20) | 国标设备码（`NULLIF('')` 函数唯一索引，空可并存） |
| name / manufacturer / model / firmware / serial_number | — | 设备静态信息 |
| device_type | VARCHAR(64) | 字典 device_type |
| online / enabled / status | TINYINT/TINYINT/VARCHAR | 运行时在线 / 启用 / 注册状态 |

**`zws_access_binding` 接入绑定**（设备 1:1）：`device_id` 唯一；`protocol`(gb28181/onvif) + `external_id`（GB码/ONVIF地址）复合唯一（`NULLIF('')`）；`config_json` 存协议凭据（对外脱敏）；`last_seen` 心跳(unix ms)。

**`zws_channel` 通道**：`internal_code` UK、`gb_code`（函数唯一）、`external_key`（协议侧标识）、`kind`（video_sensor 等）、`online/status`；`device_id` 外键。
> 不变量：通道归属只认 `zws_catalog`（C 切片）；`channel_ext.gb_json` 是协议原始存档，禁止用于归属查询。

**`zws_device_ext` / `zws_channel_ext`**：经纬度、地图层级、PTZ 类型、方位、`gb_json`、`extra_json` 等易变信息（与主表 1:1）。

**`zws_stream_profile` 码流**：`(channel_id, role)` 唯一，`selector_json` 存协议选择器（ONVIF profileToken）。

### 2.3 B 切片：能力体系（第 1 批）

- **`zws_protocol_operation`**（静态）：`(protocol, operation)` 主键，声明协议实现了哪些操作。种子本期为 `play/event/ptz/preset`（gb28181、onvif）。**云台与预置位供客户端播放器使用，web 播放器不接入**；录像查询、回放本期不做。
- **`zws_capability`**（三态）：`(channel_id, operation)` 唯一，`supported ∩ configured ∩ available` 才可用；驱动探测写入，业务只读。

### 2.4 G 切片：国标 SIP 配置

**`zws_gb_sip_config`**（单行 id=1）：`ip/port/domain/device_id/password/alarm/require_pre_register/transport/stream_mode`。批次 3 起 SIP 服务器从此表读配置。

### 2.5 G 切片：数据字典（第 2 批）

- **`zws_dict_type`**：`code`（唯一）`/name/remark/builtin/sort`。内置类型 `builtin=1` 可停用不可删。
- **`zws_dict_item`**：`(type_code, value)` 唯一，`label/sort/enabled/builtin`。
- 内置类型与种子项：
  - `device_type`：枪机/半球/球机/遥控枪机/遥控半球/多目全景/多目分割/其他
  - `channel_type`：可见光/热成像/红外/测温/其他
  - `coordinate_system`：WGS84/CGCS2000/GCJ02/BD09
  - `manufacturer`：海康/大华/宇视/华为/其他
- 第 2 批只需**只读**接口 `GET /api/v1/dict/items?type=&enabled=` 供下拉；字典页 `/dict` 的增删改后续实现。

### 2.6 D 切片：事件与报警（表已建，批次 3 起写入）

> `sql/init_zws_mysql.sql` 与 GORM 模型（`model/event.go`）已按本节定义建表；批次 3 起由 GB28181 报警/位置回调写入 `zws_event/zws_alarm`，订阅状态写 `zws_event_subscription`。ONVIF 事件在批次 4 接入。
> 事件时间用 `BIGINT` 毫秒（unix ms，与 `zws_access_binding.last_seen` 一致）；记录时间沿用 `VARCHAR(50)`。

**`zws_event_type` 事件类型（静态注册表 + 种子）**

- `code` PK（motion / line_crossing / intrusion / loitering / video_loss / tamper / audio_abnormal …）
- `name`、`category`（alarm/info）、`severity`（critical/major/warning/info）
- `alarm_eligible`（是否投影为报警）、`requires_video`、`sort`、`enabled`
- `create_time/update_time VARCHAR(50)`
- 未注册的 `event_type` 允许存在（自定义事件），不进本表。

**`zws_event` 事件（统一信封）**

- `id` PK AI；`event_id VARCHAR(64)` UK（外部事件号，幂等去重）
- `device_id` FK→device（级联删）；`channel_id` FK→channel（可空，级联删）
- `event_type VARCHAR(64)`（指向 event_type.code，可为未注册值）
- `severity VARCHAR(16)`、`status VARCHAR(16)`（new/handled/ignored）
- `occurred_at BIGINT`、`received_at BIGINT`（ms）
- `device_internal_code / channel_internal_code`（冗余，便于检索）
- `bbox_json TEXT`、`image_url VARCHAR(1024)`、`raw_json LONGTEXT`
- `source VARCHAR(16)`（gb28181/onvif，来源协议）
- `create_time VARCHAR(50)`
- 索引：`(device_id,occurred_at)`、`(channel_id,occurred_at)`、`(event_type,occurred_at)`；UK `event_id`。

**`zws_alarm` 报警（处置投影，与事件 1:1，仅 alarm_eligible 事件生成）**

- `id` PK AI；`event_id VARCHAR(64)` UK FK→event.event_id（级联删）
- `device_id`、`channel_id`（可空）、`alarm_code VARCHAR(64)`（=event_type）
- `severity`、`alarm_time BIGINT`（ms）
- `device_internal_code / channel_internal_code`（冗余）
- `longitude/latitude DECIMAL(10,7)`（沿用设备/通道扩展的坐标精度）、`bbox_json TEXT`
- `status VARCHAR(32)` 默认 `unhandled`（unhandled/handled/ignored）
- `handled_by VARCHAR(128)`、`handled_at BIGINT`、`remark VARCHAR(255)`
- `create_time VARCHAR(50)`
- 索引：`(alarm_time)`、`(status)`、`(device_id)`；UK `event_id`。

**`zws_event_source` 事件来源（可配置，批次 4 起用于 ONVIF 事件通道/来源映射）**

- `id` PK AI；`device_id` FK→device（级联删）；`channel_id` FK→channel（可空，级联删）
- `kind VARCHAR(32)`（gb_alarm / onvif_pullpoint …）、`external_key VARCHAR(255)`
- `enabled TINYINT(1)`、`config_json TEXT`
- `create_time/update_time VARCHAR(50)`

**`zws_event_subscription` 订阅/布防状态（核心）**

- `id` PK AI；`device_id` FK→device（级联删）
- `protocol VARCHAR(16)`（gb28181/onvif）
- `kind VARCHAR(32)`：GB=`catalog|mobile_position|alarm`；ONVIF=`event`
- `enabled TINYINT(1)` 默认 0（是否启用订阅）
- `cycle_sec INT`（GB SUBSCRIBE 有效期/刷新周期，默认 60）
- `interval_sec INT`（mobile_position 上报间隔，默认 0）
- `remote_id VARCHAR(128)`（GB Call-ID / ONVIF SubscriptionReference）
- `status VARCHAR(16)`（active/expired/error）
- `last_error VARCHAR(500)`、`last_notify BIGINT`（ms）、`expire_at BIGINT`（ms）
- `create_time/update_time VARCHAR(50)`
- 唯一键 `uk_sub_device_kind (device_id, kind)`；索引 `(device_id)`。

**订阅生命周期（批次 3/4 实现）**

1. 设备上线（GB REGISTER 成功 / ONVIF 连接成功）后，平台对 `enabled=1` 的 kind 自动 `SubscribeEvents`，写回 `remote_id/status=active/expire_at`。
2. 定时刷新（GB SUBSCRIBE 到期前重订）；`last_notify` 记最近一次 NOTIFY/Pull。
3. 关闭订阅：`UnsubscribeEvents`，`status` 置 ended，`enabled=0`。
4. 事件到达：驱动 → `EventSink.HandleEvent` → 按 event_type 写入 `zws_event`；`alarm_eligible` 的同步投影 `zws_alarm`。


### 2.7 E 切片：媒体节点与存储节点（自注册）

> 节点由各自服务通过 **hook（启动注册 + 心跳）** 自动 upsert 入库，页面只做**改名 + 查看状态**，不做启停/增删/远程控制。
> 在线判定：hook 心跳刷新 `online=1` 与 `last_hb`；后台巡检 `last_hb` 超过窗口（心跳 30s×3 ≈ 90s）未刷新置 `online=0`。
> `secret` 为敏感字段，GORM/出参均 `json:"-"`，永不下发前端。

**`zws_media_server` 媒体节点（ZMS）** — 来自 `on_server_started / on_server_keepalive`

- `id` PK AI；`media_server_id VARCHAR(64)` UK（ZMS 自报 `mediaServerId`）
- `name VARCHAR(128)` 展示名（默认「ZMS-<ip>」，用户可改，重注册保留）
- `ip / hook_ip VARCHAR(64)`；`secret VARCHAR(128)` 敏感
- 端口：`http_port / http_ssl_port / rtsp_port / rtsp_ssl_port / rtmp_port / rtmp_ssl_port / srt_port / webrtc_port_min / webrtc_port_max INT`
- 能力：`enable_rtsp / enable_rtmp / enable_hls / enable_srt / enable_webrtc TINYINT(1)`
- `version VARCHAR(32)`；`online TINYINT(1)`；`last_hb BIGINT`(ms，与 `access_binding.last_seen` 一致)
- `create_time / update_time VARCHAR(50)`

**`zws_storage_node` 存储节点（ZCS）** — 来自 `on_storage_started / on_storage_keepalive`

- `id` PK AI；`node_id VARCHAR(64)` UK（ZCS 自报 `mediaServerId`，默认 `zstorage`）
- `name VARCHAR(128)`（默认「ZCS-<ip>」，可改，重注册保留）；`ip / hook_ip`；`secret VARCHAR(128)` 敏感
- `http_port / rtsp_port INT`（控制端口 / RTSP 回放端口）
- 容量：`capacity_gb / used_gb BIGINT`；`slots / free_slots INT`（槽位总数 / 空闲）
- `playback_app VARCHAR(32)` 默认 `playback`（RTSP 回放 app）
- `version VARCHAR(32)`；`online TINYINT(1)`；`last_hb BIGINT`(ms)
- `create_time / update_time VARCHAR(50)`

### 2.8 G 切片：基础设施配置（对象存储 / MQTT）

> 事件管道（事件图片归档、事件消息推送）使用的单行配置；页面 `/infra` 只做配置编辑与连通性检查。
> 敏感字段（`secret_key`、`password`）不出参；保存时留空表示不修改。
> 本批只落配置与配置校验；事件管道对接（上传/发布）在事件分发批次使用这两张表。
> **MySQL / Redis 连接参数属于部署配置（`configs/config.yaml`），不入库**；`/infra` 页面可修改并写回配置文件，保存后需重启服务生效（MySQL/Redis 当前状态由运行时连接 ping 得到）。

**`zws_object_store_config` 对象存储配置**（单行 id=1）

- `id` BIGINT PK（固定 1）
- `enabled TINYINT(1)`、`provider VARCHAR(32)`（noop / minio / s3）
- `endpoint VARCHAR(255)`、`region VARCHAR(64)`、`bucket VARCHAR(128)`
- `access_key VARCHAR(128)`、`secret_key VARCHAR(256)`（敏感）
- `use_ssl TINYINT(1)`、`path_style TINYINT(1)`（MinIO 建议开）、`public_base VARCHAR(255)`（直链前缀，可空）
- `create_time / update_time VARCHAR(50)`

**`zws_mqtt_config` 消息队列配置**（单行 id=1）

- `id` BIGINT PK（固定 1）
- `enabled TINYINT(1)`、`broker VARCHAR(255)`（`tcp://host:1883` / `ssl://host:8883`）
- `client_id_prefix VARCHAR(64)`、`username VARCHAR(128)`、`password VARCHAR(256)`（敏感）
- `topic_prefix VARCHAR(128)`、`qos TINYINT`（0/1/2）、`keepalive_sec INT`
- `tls_enabled TINYINT(1)`、`ca_cert / client_cert / client_key TEXT`（证书文件路径）
- `create_time / update_time VARCHAR(50)`

## 3. ER 图

```mermaid
erDiagram
    zws_device ||--o| zws_access_binding : "接入绑定1:1"
    zws_device ||--o{ zws_channel : "拥有通道"
    zws_device ||--o| zws_device_ext : "扩展"
    zws_channel ||--o| zws_channel_ext : "扩展"
    zws_channel ||--o{ zws_stream_profile : "码流"
    zws_channel ||--o{ zws_capability : "能力三态"

    zws_device {
        bigint id PK
        varchar internal_code UK
        varchar gb_code
        varchar name
        varchar device_type
        tinyint online
        tinyint enabled
        varchar status
    }
    zws_access_binding {
        bigint id PK
        bigint device_id UK
        varchar protocol
        varchar mode
        varchar external_id
        varchar endpoint
        longtext config_json
        bigint last_seen
    }
    zws_channel {
        bigint id PK
        bigint device_id
        varchar internal_code UK
        varchar gb_code
        varchar external_key
        varchar kind
        varchar name
        tinyint online
    }
    zws_stream_profile {
        bigint id PK
        bigint channel_id
        varchar role
        text selector_json
        tinyint is_default
    }
    zws_capability {
        bigint id PK
        bigint channel_id
        varchar operation
        tinyint supported
        tinyint configured
        tinyint available
    }
    zws_protocol_operation {
        varchar protocol PK
        varchar operation PK
        varchar label
    }
    zws_dict_type ||--o{ zws_dict_item : "类型下有项"
    zws_dict_type {
        bigint id PK
        varchar code UK
        varchar name
        tinyint builtin
    }
    zws_dict_item {
        bigint id PK
        varchar type_code
        varchar value
        varchar label
        tinyint enabled
    }
    zws_device ||--o{ zws_event : "产生事件"
    zws_channel ||--o{ zws_event : "通道事件"
    zws_event ||--o| zws_alarm : "报警投影1:1"
    zws_device ||--o{ zws_event_subscription : "订阅"
    zws_event_type ||--o{ zws_event : "类型"
    zws_event {
        bigint id PK
        varchar event_id UK
        bigint device_id
        bigint channel_id
        varchar event_type
        bigint occurred_at
    }
    zws_alarm {
        bigint id PK
        varchar event_id UK
        bigint device_id
        varchar status
        bigint alarm_time
    }
    zws_event_subscription {
        bigint id PK
        bigint device_id
        varchar kind
        tinyint enabled
        varchar status
    }
    zws_event_type {
        varchar code PK
        varchar name
        varchar severity
        tinyint alarm_eligible
    }
```
