-- ============================================================================
-- zws-web-base 初始化 SQL —— 当前仅登录所需：用户表 zws_user（全库唯一表）
-- 空库直接执行本脚本即可；库名需与 configs/config.yaml 的 mysql.database 一致。
-- 契约：表前缀 zws_；时间字段 VARCHAR(50)（格式 2006-01-02 15:04:05）。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `zws_base` DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `zws_base`;

DROP TABLE IF EXISTS `zws_user`;
CREATE TABLE `zws_user`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `username`    VARCHAR(64) NOT NULL COMMENT '登录名',
    `password`    VARCHAR(100) NOT NULL COMMENT '密码哈希（bcrypt，60 字节）',
    `nickname`    VARCHAR(64) NOT NULL DEFAULT '' COMMENT '昵称',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '是否启用：1 启用 0 禁用',
    `last_login`  VARCHAR(50) NOT NULL DEFAULT '' COMMENT '最后登录时间',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_user_username` (`username`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='用户';

-- 默认管理员 admin / admin（bcrypt cost=10）。
-- 如需重置密码：`go run ./cmd/hashpass 新密码` 生成新哈希替换 password 列。
INSERT INTO `zws_user` (`username`, `password`, `nickname`, `enabled`, `create_time`, `update_time`)
VALUES ('admin', '$2a$10$59EFZVSdX8L0MrhbTEccfO4lCAHu.i0HCFcbkVRnDyyA.Px3v/DJO', '管理员', 1,
        DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- ===========================================================================
-- A. 物模型与接入 —— 设备 / 接入绑定 / 通道 / 扩展 / 码流
--    （本期实现 gb28181 + onvif 接入）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_device`;
CREATE TABLE `zws_device`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `internal_code` VARCHAR(32)  NOT NULL COMMENT '平台内码 D…（对外身份/流名/事件）',
    `gb_code`       VARCHAR(20)  DEFAULT NULL COMMENT '国标设备码（国标接入；其它协议可空）',
    `name`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '设备名称',
    `manufacturer`  VARCHAR(255) DEFAULT NULL COMMENT '厂商',
    `model`         VARCHAR(255) DEFAULT NULL COMMENT '型号',
    `firmware`      VARCHAR(255) DEFAULT NULL COMMENT '固件版本',
    `serial_number` VARCHAR(255) DEFAULT NULL COMMENT '序列号',
    `device_type`   VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备类型（字典 device_type）',
    `online`        TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '运行时在线',
    `enabled`       TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '是否启用（停用不参与调度）',
    `status`        VARCHAR(32)  NOT NULL DEFAULT 'OFF' COMMENT '注册状态',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_internal_code` (`internal_code`),
    -- 空串不进唯一键：NULLIF 让多台无国标码设备并存，真实码仍唯一（MySQL 8 函数索引）
    UNIQUE KEY `uk_device_gb_code` ((NULLIF(`gb_code`, '')))
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备（物理资产，稳定信息）';

DROP TABLE IF EXISTS `zws_access_binding`;
CREATE TABLE `zws_access_binding`
(
    `id`                 BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`          BIGINT       NOT NULL COMMENT '所属设备',
    `protocol`           VARCHAR(16)  NOT NULL COMMENT 'gb28181 | onvif',
    `mode`               VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'passive | active',
    `external_id`        VARCHAR(255) NOT NULL DEFAULT '' COMMENT '协议侧设备号（GB码/ONVIF地址）',
    `endpoint`           VARCHAR(255) DEFAULT NULL COMMENT 'ip:port',
    `config_json`        LONGTEXT COMMENT '协议凭据/参数（GB密码/ONVIF用户名密码等）',
    `status`             VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '接入状态',
    `last_seen`          BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(unix ms)',
    `create_time`        VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`        VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_binding_device` (`device_id`),
    UNIQUE KEY `uk_binding_external` (`protocol`, (NULLIF(`external_id`, ''))),
    CONSTRAINT `fk_binding_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备接入绑定(1:1)';

DROP TABLE IF EXISTS `zws_channel`;
CREATE TABLE `zws_channel`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`     BIGINT       NOT NULL COMMENT '所属设备',
    `internal_code` VARCHAR(32)  NOT NULL COMMENT '平台内码 C…（对外身份/流名/事件）',
    `gb_code`       VARCHAR(20)  DEFAULT NULL COMMENT '国标通道码（国标接入；其它协议可空）',
    `external_key`  VARCHAR(255) NOT NULL DEFAULT '' COMMENT '协议侧通道标识（GB通道码/ONVIF token）',
    `kind`          VARCHAR(32)  NOT NULL DEFAULT 'video_sensor' COMMENT 'video_sensor|audio_input|alarm_input|metadata_source',
    `channel_type`  VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '通道类型（字典 channel_type）',
    `name`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '通道名称',
    `online`        TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '在线',
    `status`        VARCHAR(32)  NOT NULL DEFAULT 'OFF' COMMENT '状态',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_channel_internal_code` (`internal_code`),
    UNIQUE KEY `uk_channel_gb_code` ((NULLIF(`gb_code`, ''))),
    KEY `idx_channel_device` (`device_id`),
    CONSTRAINT `fk_channel_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道（业务唯一事实来源）';

DROP TABLE IF EXISTS `zws_device_ext`;
CREATE TABLE `zws_device_ext`
(
    `id`            BIGINT         NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`     BIGINT         NOT NULL COMMENT '设备',
    `longitude`     DECIMAL(10, 7) DEFAULT NULL COMMENT '经度',
    `latitude`      DECIMAL(10, 7) DEFAULT NULL COMMENT '纬度',
    `address`       VARCHAR(255)   DEFAULT NULL COMMENT '地址',
    `geo_coord_sys` VARCHAR(50)    DEFAULT NULL COMMENT '坐标系',
    `remark`        VARCHAR(255)   DEFAULT NULL COMMENT '备注',
    `tags`          VARCHAR(255)   DEFAULT NULL COMMENT '标签',
    `extra_json`    LONGTEXT COMMENT '协议长尾',
    `create_time`   VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_ext_device` (`device_id`),
    CONSTRAINT `fk_device_ext_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备扩展信息（易变）';

DROP TABLE IF EXISTS `zws_channel_ext`;
CREATE TABLE `zws_channel_ext`
(
    `id`              BIGINT         NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`      BIGINT         NOT NULL COMMENT '通道',
    `longitude`       DECIMAL(10, 7) DEFAULT NULL COMMENT '经度',
    `latitude`        DECIMAL(10, 7) DEFAULT NULL COMMENT '纬度',
    `map_level`       INT            NOT NULL DEFAULT 0 COMMENT '地图层级',
    `ptz_type`        INT            NOT NULL DEFAULT 0 COMMENT '云台类型',
    `direction`       INT            NOT NULL DEFAULT 0 COMMENT '监视方位(GB方位枚举,0=未设)',
    `has_audio`       TINYINT(1)     NOT NULL DEFAULT 0 COMMENT '是否有音频',
    `enabled`         TINYINT(1)     NOT NULL DEFAULT 1 COMMENT '是否启用',
    `tags`            VARCHAR(255)   DEFAULT NULL COMMENT '标签',
    `gb_json`         LONGTEXT COMMENT '国标原始属性存档（禁止用于归属/查询，归属走 zws_catalog）',
    `extra_json`      LONGTEXT COMMENT '协议长尾（profileToken/resolution/codec…）',
    `create_time`     VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`     VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_channel_ext_channel` (`channel_id`),
    KEY `idx_channel_ext_geo` (`longitude`, `latitude`),
    CONSTRAINT `fk_channel_ext_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道扩展信息（易变：经纬度/PTZ/标签）';

DROP TABLE IF EXISTS `zws_stream_profile`;
CREATE TABLE `zws_stream_profile`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`    BIGINT       NOT NULL COMMENT '通道',
    `role`          VARCHAR(16)  NOT NULL DEFAULT 'main' COMMENT 'main|sub|third',
    `name`          VARCHAR(128) NOT NULL DEFAULT '' COMMENT '名称',
    `selector_json` TEXT COMMENT '协议选择器（ONVIF profileToken 等）',
    `codec`         VARCHAR(64)  DEFAULT NULL COMMENT '编码',
    `resolution`    VARCHAR(64)  DEFAULT NULL COMMENT '分辨率',
    `is_default`    TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否默认码流',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_profile_channel_role` (`channel_id`, `role`),
    CONSTRAINT `fk_profile_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='视频通道码流';

-- ===========================================================================
-- B. 能力体系 —— 协议能力矩阵（静态）+ 通道实例能力（三态）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_protocol_operation`;
CREATE TABLE `zws_protocol_operation`
(
    `protocol`    VARCHAR(16) NOT NULL COMMENT 'gb28181 | onvif',
    `operation`   VARCHAR(64) NOT NULL COMMENT 'play|ptz|preset|event|snapshot…',
    `label`       VARCHAR(64) NOT NULL DEFAULT '' COMMENT '展示名',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '启用',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`protocol`, `operation`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='协议能力矩阵（静态：协议实现了哪些操作）';

DROP TABLE IF EXISTS `zws_capability`;
CREATE TABLE `zws_capability`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`  BIGINT      NOT NULL COMMENT '通道',
    `operation`   VARCHAR(64) NOT NULL COMMENT 'play|ptz|preset|event|snapshot…',
    `supported`   TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '设备/协议声明支持',
    `configured`  TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '平台侧已启用（可关闭）',
    `available`   TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '运行时探测当前可用',
    `params_json` TEXT COMMENT '参数',
    `source`      VARCHAR(32) DEFAULT NULL COMMENT '探测来源',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_cap_channel_op` (`channel_id`, `operation`),
    CONSTRAINT `fk_cap_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道实例能力（三态制约操作：supported∩configured∩available）';

-- 协议能力矩阵种子：本期 gb28181/onvif 都做 登录认证/事件订阅/心跳/预览/云台，不做录像查询/回放/预置位。
INSERT INTO `zws_protocol_operation` (`protocol`, `operation`, `label`, `enabled`, `update_time`) VALUES
('gb28181', 'play',    '预览',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'ptz',     '云台',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'event',   '事件订阅', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'play',    '预览',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'ptz',     '云台',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'event',   '事件订阅', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- ===========================================================================
-- G. 国标 SIP 配置（单行，id 固定 1）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_gb_sip_config`;
CREATE TABLE `zws_gb_sip_config`
(
    `id`                   BIGINT      NOT NULL PRIMARY KEY COMMENT '固定为1',
    `ip`                   VARCHAR(64) NOT NULL COMMENT '本平台 SIP 对外 IP',
    `port`                 INT         NOT NULL COMMENT 'SIP 端口',
    `domain`               VARCHAR(32) NOT NULL COMMENT '国标域',
    `device_id`            VARCHAR(32) NOT NULL COMMENT '本平台国标编号',
    `password`             VARCHAR(64) NOT NULL DEFAULT '' COMMENT '注册密码',
    `alarm`                TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '是否订阅告警',
    `require_pre_register` TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '是否要求预注册',
    `transport`            VARCHAR(16) NOT NULL DEFAULT 'UDP' COMMENT 'SIP 传输 UDP|TCP',
    `stream_mode`          VARCHAR(16) NOT NULL DEFAULT 'UDP' COMMENT 'RTP 传输 UDP|TCP',
    `create_time`          VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`          VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间'
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='国标SIP配置';
