// Package mediaclient 媒体节点（ZMS）WebAPI 客户端。实现 application/preview.MediaClient。
package mediaclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ZMSClient 调用 ZMS 的 `/index/api/*` 控制平面。
type ZMSClient struct {
	http *http.Client
}

func NewZMSClient() *ZMSClient {
	return &ZMSClient{http: &http.Client{Timeout: 8 * time.Second}}
}

type zmsResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *ZMSClient) call(ctx context.Context, ip string, httpPort int, secret, path string, q url.Values) (*zmsResp, error) {
	if secret != "" {
		q.Set("secret", secret)
	}
	u := fmt.Sprintf("http://%s:%d/index/api/%s?%s", ip, httpPort, path, q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var r zmsResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("ZMS 响应解析失败: %s", string(body))
	}
	if r.Code != 0 {
		return &r, fmt.Errorf("ZMS 错误[%d]: %s", r.Code, r.Msg)
	}
	return &r, nil
}

func (c *ZMSClient) OpenRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string, tcpMode int) (int, error) {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	q.Set("port", "0")
	q.Set("tcp_mode", strconv.Itoa(tcpMode))
	r, err := c.call(ctx, ip, httpPort, secret, "rtp/open", q)
	if err != nil {
		return 0, err
	}
	var data struct {
		Port int `json:"port"`
	}
	if err := json.Unmarshal(r.Data, &data); err != nil || data.Port == 0 {
		return 0, fmt.Errorf("ZMS 未返回收流端口")
	}
	return data.Port, nil
}

func (c *ZMSClient) CloseRTP(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "rtp/close", q)
	return err
}

func (c *ZMSClient) CloseStream(ctx context.Context, ip string, httpPort int, secret, app, stream string) error {
	q := url.Values{}
	q.Set("app", app)
	q.Set("stream", stream)
	_, err := c.call(ctx, ip, httpPort, secret, "media/close", q)
	return err
}

// AddStreamProxy 让 ZMS 以 RTSP 拉流方式代理一路源流（ONVIF 预览用），返回代理 key（删除时用）。
// ZMS 接口：GET /index/api/proxy/add；rtp_type=0 表示 TCP 拉流；auto_close=1 无人观看自动关流。
func (c *ZMSClient) AddStreamProxy(ctx context.Context, ip string, httpPort int, secret, app, stream, sourceURL string) (string, error) {
	q := url.Values{}
	q.Set("vhost", "__defaultVhost__")
	q.Set("app", app)
	q.Set("stream", stream)
	q.Set("url", sourceURL)
	q.Set("rtp_type", "0")
	q.Set("enable_hls", "0")
	q.Set("enable_mp4", "0")
	q.Set("enable_audio", "1")
	q.Set("add_mute_audio", "0")
	q.Set("auto_close", "1")
	r, err := c.call(ctx, ip, httpPort, secret, "proxy/add", q)
	if err != nil {
		return "", err
	}
	var data struct {
		Key string `json:"key"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &data)
	}
	return data.Key, nil
}

// DelStreamProxy 按代理 key 删除 RTSP 拉流代理。
func (c *ZMSClient) DelStreamProxy(ctx context.Context, ip string, httpPort int, secret, key string) error {
	q := url.Values{}
	q.Set("key", key)
	_, err := c.call(ctx, ip, httpPort, secret, "proxy/del", q)
	return err
}

// Streams 返回某 app 下当前**有数据在流**（bytesSpeed>0）的流名集合。
func (c *ZMSClient) Streams(ctx context.Context, ip string, httpPort int, secret, app string) (map[string]bool, error) {
	q := url.Values{}
	if app != "" {
		q.Set("app", app)
	}
	r, err := c.call(ctx, ip, httpPort, secret, "media/list", q)
	if err != nil {
		return nil, err
	}
	var items []struct {
		App        string `json:"app"`
		Stream     string `json:"stream"`
		BytesSpeed int64  `json:"bytesSpeed"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &items)
	}
	out := make(map[string]bool, len(items))
	for _, it := range items {
		if app != "" && it.App != app {
			continue
		}
		if it.BytesSpeed > 0 {
			out[it.Stream] = true
		}
	}
	return out, nil
}
