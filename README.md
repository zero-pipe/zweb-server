# zws-web-base（zweb-server）

设备接入物联中台 —— 从零重写。设计契约总纲见 `docs/zws本体模型.md`，工程契约见 `CLAUDE.md`。

## 当前已完成

- 登录功能（前后端 + 单表 `zws_user`，默认 admin/admin）
- 整体前端框架：双列侧栏 / 顶栏 / 多页签 / 登录页 / Element 主题统一（见 `docs/zws本体模型.md` §3 前端规范）
- 业务页在菜单规范中登记，未实现者显示占位页，逐一接入。

## 目录结构

```
zweb-server/
├── cmd/
│   ├── server/          # 后端入口
│   └── hashpass/        # bcrypt 密码哈希生成器
├── configs/config.yaml  # 应用配置
├── sql/init_zws_mysql.sql  # 全量建库脚本（唯一 DDL 入口）
├── docs/
│   └── zws本体模型.md      # 设计契约总纲（数据模型 ER / 设备接入计划 / 前端规范 / 前端交互 / 页面业务矩阵）
├── internal/            # 后端（分层：domain / application / infrastructure / interfaces）
│   ├── domain/user/       # 领域实体 + Repository 接口
│   ├── application/auth/  # 认证应用服务（只依赖 domain）
│   ├── infrastructure/    # 持久化(GORM)、JWT
│   └── interfaces/http/   # 路由、handler、中间件、统一响应
├── frontend/            # Vue 2.6 + Element UI + Vite
│   └── src/
│       ├── styles/        # 设计令牌 + 全局样式 + Element 主题
│       ├── layout/        # 双列侧栏 / 顶栏 / 页签 / 菜单规范(menu.js)
│       ├── views/         # 页面（Login / dashboard / PlaceholderPage）
│       ├── api/ router/ store/ utils/ components/
├── CLAUDE.md            # 工程契约（先读）
└── Makefile
```

## 快速开始

### 0. 配置

```bash
cp configs/config.example.yaml configs/config.yaml
# 编辑 configs/config.yaml 填入你的 MySQL 账号密码（config.yaml 已在 .gitignore，不会入库）
```

### 1. 建库

```bash
mysql < sql/init_zws_mysql.sql
```

（库名 `zws_base`，与 `configs/config.yaml` 一致；如本地 root 有密码请改配置。）

### 2. 启动后端

```bash
make run
# 或：go run ./cmd/server -config configs/config.yaml
# 监听 :18091
```

### 3. 启动前端

```bash
make frontend-install
make frontend-dev
# 打开 http://localhost:18092，默认 admin/admin
```

## 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | /api/v1/auth/login | 登录，body `{username,password}` → `{token,expireAt,user}` |
| GET  | /api/v1/auth/profile | 需 `Authorization: Bearer <token>` |
| GET  | /health | 健康检查 |

统一响应：`{code,msg,data}`，`code=0` 成功。

## 账号

默认 `admin / admin`。重置密码：

```bash
go run ./cmd/hashpass 新密码
# 将输出哈希替换 sql 中 password 列，或直接 UPDATE zws_user
```
