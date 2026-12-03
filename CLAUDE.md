# CLAUDE.md — zweb-server 工程契约

> AI / 开发者进入本仓库的第一道闸门。任何改动前先读本文件。
> 本仓库是 zero-web-server 的**从零重写**，目标：契约先行、边界清晰、每个功能可独立验收。

## ★ 当前进度与下一步（新会话先读这里）

**已完成并已提交（master）**：
- 登录功能（后端 Go 分层 + 前端 Vue2/Element 双列侧栏框架），默认 admin/admin
- **设备接入第 1 批地基**：3rdpart 两库迁移、A/B/G 表、分层骨架、channeldrv 接口
- **第 2 批设备/通道管理**：设备/通道 CRUD、数据字典、`/devices` 页
- **第 3 批 GB28181（进行中）**：SIP 启动/REGISTER 鉴权/心跳/目录同步/报警位置落库/订阅开关与续订/心跳超时离线/DeviceInfo 自动补全/事件·报警页
- **第 4 批 ONVIF（已实现，真机验证通过）**：主动鉴权 + DeviceInfo 补全 + 媒体 profile 发现落通道/码流/能力 + 心跳探活与离线巡检 + PullPoint 事件订阅（开关/拉取/续订，事件进 D 切片）；后台每 15s 扫描启用设备自动发现
- **预览 + 录制与回放（E 切片）**：GB/ONVIF 预览取流 + Jessibuca 弹窗播放器（ONVIF 经 ZMS `proxy/add` RTSP 拉流代理）；媒体/存储节点与会话；**设备维度连续录制**（复用预览→ZCS 拉流落 PS）+ 云端录像按通道按天时间轴回放（ZCS HTTP-FLV）
- **C 目录与归属**：行政区划 / 业务分组（自关联树）+ 目录挂载 `zws_catalog`（多态，target_type=device/channel）+ 设备-区域挂载（增删随设备级联清理）+ 一键建树（内嵌 civilcode）/ 区划编码映射；`/region`、`/group` 页
- **C+ 目录体验改造与级联地基**：统一 20 位国标码解析模块 `domain/gbcode`；业务分组码=20 位国标节点码（根 215 / 子 216，自动生成）；区划码校验（2/4/6/8 级联）；节点移动（同树、防环）；GB 目录上报字段落 `channel_ext`（civil_code/gb_parent_id/gb_business_group）+ 可开关自动按区划挂载（`gb_sip_config.auto_mount_catalog`）；无码设备自动分配国标码（`zws_gb_code_seq` 原子取号）；`/catalog/preview` 国标目录预览；前端「名称优先、编码折叠」+ 移动/预览交互。**未做**真实级联信令（注册/目录推送）
- **前端复用模块**：播放器升级为全局单例插件 `this.$player.open/openUrl`（单弹窗、浅色加载态持续到首帧、换通道/换地址重建播放引擎）；电子地图画布抽为可复用 `components/map/MapCanvas.vue`，`/map` 只做编排
- **客户端 API 契约（zplayer-base 桌面客户端）**：`api/openapi.json` 为 SSOT（`make api` 生成 Go/C++ 类型与路径常量，`make api-check` 防漂移，已进 `verify-local`）；`/api/v1/client/*`（统一目录树 / 直播 / 云台 / 预置位 / 云端回放）；服务端 PTZ 按协议分发（GB 复用 access，ONVIF 补透传）；客户端已改按契约对接。**铁律：双击通道只播放，云台/预置位仅用户手动触发**（详见 `docs/zws本体模型.md` §2 客户端 API 契约）

- **控制能力（云台 / 预置位 / 巡航 / 定位与状态查询，协议层已实现，待真机）**：GB（MANSCDP PTZ 8 方向 + 变倍 + 停止；预置位 0x81 设置 / 0x82 调用 / 0x83 删除 + PresetQuery 列表；2022 PTZPosition 位置查询；巡航 0x84 加点 / 0x85 删点 / 0x86 速度 / 0x87 停留 / 0x88 启动 + CruiseTrackList/Track 查询，停止=PTZ stop）与 ONVIF（ContinuousMove / Stop；GetPresets / SetPreset / GotoPreset / RemovePreset；AbsoluteMove / RelativeMove / GetStatus；PresetTour 增删改查与 Start/Stop/Pause）；速度档位 1~10 映射到两端原生速度。GB 无绝对/相对定位与巡航路线建删（组号固定 0~255），对应接口返回「不支持」。客户端契约新增 `ptz/status`、`ptz/absolute|relative`、`cruise/*` 一组端点。完整矩阵见 `docs/zws本体模型.md` §2「设备接入与控制能力矩阵」
- **设备存储与云端存储区分（Phase 0 地基）**：`zws_device.storage_kind`（cloud/device）为回放链路唯一判定；添加 NVR 默认 `device`；回放按通道反查来源分发（`record.SegmentProvider`，云=ZCS、设备本地=`application/playback`）；NVR 开启云端录制自动切 `cloud`。**客户端契约不变**（只认通道+时间+不透明片段标识）。
- **设备侧录像 P1a（GB28181 已实现）**：`domain/port.PlaybackDriver` 协议 SPI + `application/playback` 编排；GB 走 RecordInfo 检索 + Playback INVITE（ZMS 出 `*_playback` 流），MediaStatus 121 自动回收；`gb28181` 协议操作种子新增 `record/playback`；客户端 catalog 对 `storage_kind=device` 通道带 `record/playback` 能力
- **设备侧录像 P1b（ONVIF Profile G 已实现）**：3rdpart/onvif-go 新增 Recording Search / Replay（FindRecordings + 轮询结果 + EndSearch、GetReplayUri）；`application/onvif` 提供 SearchRecordings/ReplayURI；`application/playback` 新增 onvifDriver（检索录像条目 → GetReplayUri → ZMS `proxy/add` 拉流代理出 `*_playback` 流）；`onvif` 协议操作种子新增 `record/playback`；设备片段 `segmentId` 改为片段结束时间正数编码（兼容客户端 recordId>0 校验）。**ONVIF 按时间起播**依赖媒体节点在 RTSP PLAY 带 `Require: onvif-replay` + clock Range：本端已向 ZMS 传 `replay=1&range_from/range_to`，ZMS 支持前从录像起点拉流

**后续规划（未开始）**：国标级联（上级/下级平台注册与目录推送，协议库已带 `cascade.Client`）+ 设备接入插件化（收敛 `preview.create`/`access` 的协议分支到 `channeldrv.Registry`，见 `docs/zws本体模型.md` §2「扩展点与后续规划」）+ **ZMS 支持 ONVIF Replay 起播区间参数**（`proxy/add?replay=1&range_from=&range_to=`，本端已按此契约调用）+ **P2 SDK 插件回放**（待用户重新设计简化方案）

**路线图**（详见 `docs/zws本体模型.md` §2 设备接入实施计划）：

| 批次 | 内容 | 状态 |
|---|---|---|
| 1 地基 | 表 + 3rdparty + 骨架 | ✅ 已完成 |
| 2 设备/通道管理 | 设备、通道、绑定 CRUD + 前端 `/devices` 页 | ✅ 已完成 |
| 3 GB28181 接入 | SIP 服务器 + REGISTER 鉴权 + 心跳 + 目录同步 | 🔄 **进行中（待真机联调）** |
| 4 ONVIF 接入 | 设备鉴权 + profile 发现 + 心跳 + 事件订阅 | ✅ 已实现（真机验证；ONVIF 预览已可用） |
| 5 预览 | 媒体节点 + mediakit + 播放器（只播放） | 🔄 **ONVIF 已通（RTSP 拉流代理）；GB 待真机联调** |
| 5+ 目录地基 | gbcode 统一编码 + 215/216 分组码 + 目录上报落库/自动挂载 + 编码分配 + 目录预览 | ✅ 已实现（未做级联信令） |
| 6 云台 | PTZ 控制 + 预置位 + 巡航 + 定位/状态查询（协议层，供客户端播放器） | ✅ 已实现（方向+速度+停止、预置位、巡航、PTZ 状态/绝对相对定位；待真机；GB 无绝对定位与巡航建删） |

**本期范围契约（做 / 不做，硬边界）**：
- 协议：只做 **gb28181 / onvif**。
- 能力（协议层）：**预览 / 云台 / 预置位 / 事件订阅**。其中**云台与预置位仅经接口提供给客户端播放器**；**web 播放器只做播放，不做云台/预置位 UI**。
- **不做**：国标级联（上级/下级平台）、SDK 插件回放（P2 待重新设计）；**设备侧录像查询/回放已实现**（GB28181 P1a / ONVIF Profile G P1b；ONVIF 按时间起播待 ZMS 扩展）；**平台自录（ZCS）的云端录像回放除外**（见 E 切片）。
- 预览依赖外部 ZMS 媒体服务器（已具备实例）。
- **录制/回放统一由 ZCS（zstorage）承担**（PS 落盘 + RTSP 回放）；**不使用 ZMS 的 MP4 录制**。ZMS 只做实时预览转封装，不做录像归档。

> 范围决策只写在本契约与 `docs/zws本体模型.md` §2，**不要写进 UI 页面**（页面只对用户展示操作相关信息，如"保存后需重启"）。

**接手第一件事**：跟我说「继续批 3」或「开始批 4」即可，我会按 `docs/zws本体模型.md`（§5 页面业务矩阵、§4 前端交互规范）和本文件契约推进。

## 0. 这个项目在做什么

设备接入物联中台：设备 → 通道（多） → 码流 + 能力集合，叠加目录、事件、媒体、存储、路线等业务。
**先把数据模型 / 页面展示契约定好，再写业务。**

## 1. 唯一事实源（SSOT）——顺序不可乱

改结构必须**同一次改动里同步三处**：

1. `docs/zws本体模型.md` §1 数据模型（设计权威，先改）
2. `sql/init_zws_mysql.sql`（全量 DDL，唯一建库脚本）
3. `internal/infrastructure/persistence/model/`（GORM 模型：`entity.go`、`access.go` 等）

禁止业务代码 `CREATE/ALTER TABLE`；禁止新增"只存在于 AutoMigrate 却没进 DDL"的表。

## 2. 业务切片（新表/新功能必须归入其一）

| 切片 | 表 | 页面/接口 |
|---|---|---|
| A 物模型与接入 | device / access_binding / channel / *_ext / stream_profile | /devices、/assets、通道列表 |
| B 能力体系 | protocol_operation（静态矩阵）+ capability | 通道"能力集" |
| C 目录与归属 | region / group / catalog | 区划、分组 |
| D 事件与报警 | event_type / event / alarm / event_source / event_subscription | /events、/alarm |
| E 媒体与存储 | media_server / storage_node / record_plan(+item,+channel) / cloud_record / stream_proxy / stream_push | /mediaServer、/recordPlan、/cloudRecord |
| F 业务叠加 | route / route_point 等 | /map、路线管理 |
| G 用户与配置 | user / role / api_key / access_token / gb_sip_config / object_store_config / mqtt_config / audit_log / dict | /user、/role、/dict、/infra、/gbConfig |

本期已落地：**G 的 `zws_user`（登录）** + **A 物模型与接入 + B 能力体系 + G 国标 SIP 配置**（第 1 批地基）、**设备/通道管理与国标配置页**（第 2 批）、**GB28181 接入**（第 3 批）、**E 预览/录制/回放**、**C 目录与归属（行政区划 / 业务分组 / 目录挂载 / 区划编码映射）**。接入协议只做 gb28181 / onvif；能力（协议层）做 预览/云台/预置位/事件订阅（云台与预置位仅客户端播放器用，web 只播放）+ GB28181 设备侧录像检索/回放（P1a）+ ONVIF Profile G 设备侧录像检索/回放（P1b）。每完成一批、验收并提交后，再进入下一批。

**第三方协议库**：`3rdpart/gb28181-go`（独立 module，go.mod 用 `replace` 指向本地）、`3rdpart/onvif-go`（本模块内普通包）。业务代码通过 `internal/application/channeldrv` 的 `Driver` 接口调用，不直接依赖其内部实现细节。

## 3. 硬约束（不变量 invariants）

- 表前缀统一 `zws_`。
- 时间字段沿用 `VARCHAR(50)`（`2006-01-02 15:04:05`），不私自改 DATETIME。
- 归属唯一事实源、能力两层、录像计划关联表等不变量在对应切片落地时，按 `docs/zws本体模型.md` §1 对该切片的定义执行；旧工程里的"目录归属查 JSON / 录像计划双写 / group 靠 code 位"等旧模式**不要复制**。
- 能力/事件/协议标识只能用常量（落地相应切片时建立 `internal/capability/names.go` 等），禁止业务代码硬编码字符串。

## 4. 分层契约（application 层依赖白名单）

`internal/application/*` 的 import **只允许**：`domain/*`（含 domain/port/dto）+ `capability` + `gbsip` + `config`。
不得 import `infrastructure/*`、`interfaces/*`。持久化经 domain 定义的 Repository 接口注入。
（token 签发经 application 定义的 `TokenIssuer` 接口由 infrastructure 实现。）

## 5. 页面展示与前端契约

- 前端视觉/布局/菜单/登录的唯一权威：`docs/zws本体模型.md` §3 前端规范（设计令牌在 `frontend/src/styles/variables.scss`，菜单在 `frontend/src/layout/menu.js`）。新页面必须按规范产出，禁止临时造色/造布局。
- **已删除菜单不得迁回**：分屏监控 `/live`、插件管理 `/plugins`、资源监控 `/dashboard`、历史日志、实时日志、一级「系统配置」（数据字典 `/dict` 并入运维管理）。登录落地页为 `/devices`。
- 每个业务页展示哪些字段、筛什么、依赖哪些能力，落地时在 `docs/zws本体模型.md` §5 页面业务矩阵 登记后再写前后端。前端禁止临时拼后端不存在的字段。
- 新增页面：在 `layout/menu.js` 加二级菜单项 + 在 `router/index.js` 的 `implemented` 映射挂组件（路由自动生成）。

## 6. 提交与流程

- 提交只用 `OldChen` 账号，**不加 AI 签名**，**不 push**（除非用户明确要求）。
- 改表/迁移后必须能 `make verify-local` 与 `go build ./...`。
- 一个功能 = 一次可验收的完整闭环，验收并提交后再开下一个。

## 7. 常用命令

```bash
go build ./...                 # 编译
go vet ./...                   # 静态检查
go test ./...                  # 单测
make verify-local              # 本地构建校验（GOPROXY=https://goproxy.cn）
mysql < sql/init_zws_mysql.sql # 空库重建（开发期）
cp configs/config.example.yaml configs/config.yaml  # 首次：填真实 MySQL 密码（config.yaml 不入库）
cd frontend && npm run dev     # 前端开发（Vite，端口见启动输出，默认 18092；代理 /api → 18091）
```
