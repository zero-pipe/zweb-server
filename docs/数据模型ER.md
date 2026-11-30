# zws-web-base 数据模型 ER

> 本文件是数据库设计的**唯一权威（SSOT）**。改结构顺序：本文件 → `sql/init_zws_mysql.sql` → `internal/infrastructure/persistence/model/entity.go`。
>
> 当前阶段：**设备接入（gb28181 + onvif）——第 1 批地基**。已落地：登录用户表 + A 物模型与接入切片 + B 能力体系 + G 国标 SIP 配置。后续批次按表逐步接入。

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
| G 用户与配置 | **登录已实现**；国标 SIP 配置已建表 | `zws_user`、`zws_gb_sip_config` |
| A 物模型与接入 | **本期实现（第 1 批）** | `zws_device`、`zws_access_binding`、`zws_channel`、`zws_device_ext`、`zws_channel_ext`、`zws_stream_profile` |
| B 能力体系 | **本期实现（第 1 批）** | `zws_protocol_operation`、`zws_capability` |
| C 目录与归属 | 待实现 | （后续登记） |
| D 事件与报警 | 待实现（事件订阅产出，批次 3/4 起接入） | （后续登记） |
| E 媒体与存储 | 预览需媒体节点（批次 5） | `zws_media_server`（后续建表） |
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

- **`zws_protocol_operation`**（静态）：`(protocol, operation)` 主键，声明协议实现了哪些操作。种子本期仅 `play/ptz/event`（gb28181、onvif），**不做 preset/record/playback/snapshot**。
- **`zws_capability`**（三态）：`(channel_id, operation)` 唯一，`supported ∩ configured ∩ available` 才可用；驱动探测写入，业务只读。

### 2.4 G 切片：国标 SIP 配置

**`zws_gb_sip_config`**（单行 id=1）：`ip/port/domain/device_id/password/alarm/require_pre_register/transport/stream_mode`。批次 3 起 SIP 服务器从此表读配置。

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
```
