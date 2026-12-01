// Package storageclient 存储节点（ZCS）WebAPI 客户端。实现 application/record.StorageClient。
// 控制面统一 GET /index/api/zstorage/* 带 secret；返回 {code,msg,data}，code==0 成功。
package storageclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ZCSClient 调用 ZCS 的 `/index/api/zstorage/*` 控制平面。
type ZCSClient struct {
	http *http.Client
}

func NewZCSClient() *ZCSClient {
	return &ZCSClient{http: &http.Client{Timeout: 8 * time.Second}}
}

type zcsResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *ZCSClient) call(ctx context.Context, ip string, httpPort int, secret, path string, q url.Values) (*zcsResp, error) {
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
	var r zcsResp
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("ZCS 响应解析失败: %s", string(body))
	}
	if r.Code != 0 {
		return &r, fmt.Errorf("ZCS 错误[%d]: %s", r.Code, r.Msg)
	}
	return &r, nil
}

// RecordStart 启动某通道连续录制；pullURL 为空时 ZCS 从配置的 pull_host /live/<channel> 拉流。
func (c *ZCSClient) RecordStart(ctx context.Context, ip string, httpPort int, secret, channel, pullURL string) error {
	q := url.Values{}
	q.Set("channel", channel)
	if pullURL != "" {
		q.Set("url", pullURL)
	}
	_, err := c.call(ctx, ip, httpPort, secret, "zstorage/record/start", q)
	return err
}

// RecordStop 停止某通道录制。
func (c *ZCSClient) RecordStop(ctx context.Context, ip string, httpPort int, secret, channel string) error {
	q := url.Values{}
	q.Set("channel", channel)
	_, err := c.call(ctx, ip, httpPort, secret, "zstorage/record/stop", q)
	return err
}

// ZCSTask ZCS 当前录制任务（record/list 项）。
type ZCSTask struct {
	Channel   string
	Recording bool
	Online    bool
	StartedMs int64
}

// RecordList 列出 ZCS 当前所有录制任务。
func (c *ZCSClient) RecordList(ctx context.Context, ip string, httpPort int, secret string) ([]ZCSTask, error) {
	r, err := c.call(ctx, ip, httpPort, secret, "zstorage/record/list", url.Values{})
	if err != nil {
		return nil, err
	}
	var data struct {
		Items []struct {
			Channel   string `json:"channel"`
			Recording int    `json:"recording"`
			Online    int    `json:"online"`
			StartedMs int64  `json:"startedMs"`
		} `json:"items"`
	}
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &data); err != nil {
			return nil, err
		}
	}
	out := make([]ZCSTask, 0, len(data.Items))
	for _, it := range data.Items {
		out = append(out, ZCSTask{Channel: it.Channel, Recording: it.Recording != 0, Online: it.Online != 0, StartedMs: it.StartedMs})
	}
	return out, nil
}

// RecordDelete 删除若干录像槽（按槽号，逗号分隔）。返回 ZCS 实际删除的槽数。
// ZCS 只对“已封口且无读者”的槽生效；正在播放/未封口的槽不会被删（deleted 计数不含它）。
func (c *ZCSClient) RecordDelete(ctx context.Context, ip string, httpPort int, secret string, slots []uint32) (int, error) {
	if len(slots) == 0 {
		return 0, fmt.Errorf("无待删除槽位")
	}
	parts := make([]string, 0, len(slots))
	for _, s := range slots {
		parts = append(parts, strconv.FormatUint(uint64(s), 10))
	}
	q := url.Values{}
	q.Set("slots", strings.Join(parts, ","))
	r, err := c.call(ctx, ip, httpPort, secret, "zstorage/record/delete", q)
	if err != nil {
		return 0, err
	}
	var data struct {
		Deleted int `json:"deleted"`
	}
	if len(r.Data) > 0 {
		_ = json.Unmarshal(r.Data, &data)
	}
	return data.Deleted, nil
}
