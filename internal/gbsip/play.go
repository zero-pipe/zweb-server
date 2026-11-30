package gbsip

import (
	"github.com/zero-pipe/gb28181-go/sdp"
	"github.com/zero-pipe/gb28181-go/server"
	"github.com/zero-pipe/gb28181-go/ssrc"
)

// Domain 返回平台国标域。
func (m *Manager) Domain() string { return m.cfg.Domain }

// InvitePlay 向设备发起实时播放 INVITE（媒体由 ZMS 接收）。
// deviceID 为设备国标码（同注册身份）；channelGBID 为通道国标码；streamMode 仅支持 UDP / TCP-PASSIVE。
func (m *Manager) InvitePlay(deviceID, channelGBID, sdpBody, ssrcCode, stream, streamMode string) error {
	p, err := m.peer(deviceID)
	if err != nil {
		return err
	}
	return m.srv.SendInvitePlay(p, server.InviteTarget{ChannelID: channelGBID}, sdpBody, ssrcCode, stream, streamMode, nil, nil)
}

// CloseInvite 结束某路流的 INVITE 会话（发 BYE）。
func (m *Manager) CloseInvite(stream string) error { return m.srv.CloseInviteSession(stream) }

// BuildPlaySDP 构造实时播放 SDP（封装第三方 sdp 包，避免 application 直接依赖 3rdpart）。
func BuildPlaySDP(deviceID, sdpIP string, port int, ssrcCode, streamMode string) string {
	return sdp.BuildPlay(deviceID, sdpIP, port, ssrcCode, streamMode, "")
}

// PlaySSRC 生成实时播放 SSRC。
func PlaySSRC(domain string, seq int) string { return ssrc.Play(domain, seq) }
