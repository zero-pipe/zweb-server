// Package catalog 目录与归属应用服务：行政区划 / 业务分组树、设备挂载、区划编码映射。
package catalog

import (
	"errors"
	"fmt"
	"strings"
	"time"

	domcatalog "zweb-server/internal/domain/catalog"
	"zweb-server/internal/domain/civilcode"
)

var (
	ErrCodeRequired   = errors.New("请输入编码")
	ErrNameRequired   = errors.New("请输入名称")
	ErrCodeExists     = errors.New("编码已存在")
	ErrRegionNotFound = errors.New("行政区划不存在")
	ErrGroupNotFound  = errors.New("业务分组不存在")
	ErrNoDevices      = errors.New("请选择设备")
	ErrDeviceNotFound = errors.New("所选设备不存在")
)

const timeLayout = "2006-01-02 15:04:05"

// Service 目录与归属应用服务。
type Service struct {
	repo domcatalog.Repository
	now  func() time.Time
}

func NewService(repo domcatalog.Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// NodeInput 树节点新增/编辑入参。
type NodeInput struct {
	ParentID *int64 `json:"parentId"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Sort     int    `json:"sort"`
}

// ---------------- 行政区划 ----------------

func (s *Service) RegionChildren(parentID *int64) ([]*domcatalog.Node, error) {
	return s.repo.ListRegionNodesByParent(parentID)
}

func (s *Service) CreateRegion(in NodeInput) (*domcatalog.Region, error) {
	code, name, err := s.validateNode(in)
	if err != nil {
		return nil, err
	}
	exist, err := s.repo.GetRegionByCode(code)
	if err != nil {
		return nil, err
	}
	if exist != nil {
		return nil, ErrCodeExists
	}
	if in.ParentID != nil {
		p, err := s.repo.GetRegion(*in.ParentID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, ErrRegionNotFound
		}
	}
	now := s.now().Format(timeLayout)
	reg := &domcatalog.Region{ParentID: in.ParentID, Code: code, Name: name, Sort: in.Sort, CreateTime: now, UpdateTime: now}
	if err := s.repo.CreateRegion(reg); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return reg, nil
}

func (s *Service) UpdateRegion(id int64, in NodeInput) (*domcatalog.Region, error) {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return nil, err
	}
	if reg == nil {
		return nil, ErrRegionNotFound
	}
	code, name, err := s.validateNode(in)
	if err != nil {
		return nil, err
	}
	exist, err := s.repo.GetRegionByCode(code)
	if err != nil {
		return nil, err
	}
	if exist != nil && exist.ID != id {
		return nil, ErrCodeExists
	}
	// 上级不支持在此修改（避免环）；移动节点需单独交互。
	reg.Code = code
	reg.Name = name
	reg.Sort = in.Sort
	reg.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateRegion(reg); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return reg, nil
}

// DeleteRegion 删除该区划节点及其全部下级；catalog 挂载与编码映射由 FK 级联清除，不动设备。
func (s *Service) DeleteRegion(id int64) error {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	ids, err := s.repo.CollectRegionDescendantIDs(id)
	if err != nil {
		return err
	}
	return s.repo.DeleteRegionsByIDs(ids)
}

// BuildFromCivilCode 按区划编码一键建树：自动补齐上级链路，已存在的跳过。返回新建节点数。
func (s *Service) BuildFromCivilCode(code string) (int, error) {
	chain := civilcode.Ancestors(strings.TrimSpace(code))
	if len(chain) == 0 {
		return 0, fmt.Errorf("未找到行政区划编码: %s", strings.TrimSpace(code))
	}
	var parentID *int64
	created := 0
	for _, item := range chain {
		exist, err := s.repo.GetRegionByCode(item.Code)
		if err != nil {
			return created, err
		}
		if exist != nil {
			pid := exist.ID
			parentID = &pid
			continue
		}
		now := s.now().Format(timeLayout)
		reg := &domcatalog.Region{ParentID: parentID, Code: item.Code, Name: item.Name, CreateTime: now, UpdateTime: now}
		if err := s.repo.CreateRegion(reg); err != nil {
			return created, err
		}
		pid := reg.ID
		parentID = &pid
		created++
	}
	return created, nil
}

// CivilChildren 区划编码的直接下级（一键建树三级联想）。
func (s *Service) CivilChildren(parent string) []civilcode.RegionItem {
	return civilcode.GetAllChild(parent)
}

// ---------------- 业务分组 ----------------

func (s *Service) GroupChildren(parentID *int64) ([]*domcatalog.Node, error) {
	return s.repo.ListGroupNodesByParent(parentID)
}

// CreateGroup 新建业务分组节点。编码即「20 位国标节点码」：选填，留空自动生成。
// （级联时该编码作为 GB 目录 215/216 节点的 DeviceID。）
func (s *Service) CreateGroup(in NodeInput) (*domcatalog.Group, error) {
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	code, err := s.resolveNewGroupCode(in.Code)
	if err != nil {
		return nil, err
	}
	if in.ParentID != nil {
		p, err := s.repo.GetGroup(*in.ParentID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, ErrGroupNotFound
		}
	}
	now := s.now().Format(timeLayout)
	g := &domcatalog.Group{ParentID: in.ParentID, Code: code, Name: name, Sort: in.Sort, CreateTime: now, UpdateTime: now}
	if err := s.repo.CreateGroup(g); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return g, nil
}

func (s *Service) UpdateGroup(id int64, in NodeInput) (*domcatalog.Group, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return nil, err
	}
	if g == nil {
		return nil, ErrGroupNotFound
	}
	name, err := s.validateName(in)
	if err != nil {
		return nil, err
	}
	// 编码留空表示不修改（保留原国标节点码）。
	code := strings.TrimSpace(in.Code)
	if code != "" {
		if err := validateGroupCode(code); err != nil {
			return nil, err
		}
		exist, err := s.repo.GetGroupByCode(code)
		if err != nil {
			return nil, err
		}
		if exist != nil && exist.ID != id {
			return nil, ErrCodeExists
		}
		g.Code = code
	}
	g.Name = name
	g.Sort = in.Sort
	g.UpdateTime = s.now().Format(timeLayout)
	if err := s.repo.UpdateGroup(g); err != nil {
		if isDupKey(err) {
			return nil, ErrCodeExists
		}
		return nil, err
	}
	return g, nil
}

func (s *Service) DeleteGroup(id int64) error {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return err
	}
	if g == nil {
		return ErrGroupNotFound
	}
	ids, err := s.repo.CollectGroupDescendantIDs(id)
	if err != nil {
		return err
	}
	return s.repo.DeleteGroupsByIDs(ids)
}

// ---------------- 设备挂载 ----------------

func (s *Service) MountRegionDevices(regionID int64, deviceIDs []int64) error {
	if err := s.ensureRegion(regionID); err != nil {
		return err
	}
	return s.mountDevices(&regionID, nil, deviceIDs)
}

func (s *Service) UnmountRegionDevices(regionID int64, deviceIDs []int64) error {
	if err := s.ensureRegion(regionID); err != nil {
		return err
	}
	return s.unmountDevices(&regionID, nil, deviceIDs)
}

func (s *Service) RegionDevices(regionID int64, page, count int, query, protocol, status string) ([]*domcatalog.MountedDevice, int64, error) {
	if err := s.ensureRegion(regionID); err != nil {
		return nil, 0, err
	}
	page, count = normalizePage(page, count)
	return s.repo.ListMountedDevices(&regionID, nil, page, count, query, protocol, status)
}

func (s *Service) MountGroupDevices(groupID int64, deviceIDs []int64) error {
	if err := s.ensureGroup(groupID); err != nil {
		return err
	}
	return s.mountDevices(nil, &groupID, deviceIDs)
}

func (s *Service) UnmountGroupDevices(groupID int64, deviceIDs []int64) error {
	if err := s.ensureGroup(groupID); err != nil {
		return err
	}
	return s.unmountDevices(nil, &groupID, deviceIDs)
}

func (s *Service) GroupDevices(groupID int64, page, count int, query, protocol, status string) ([]*domcatalog.MountedDevice, int64, error) {
	if err := s.ensureGroup(groupID); err != nil {
		return nil, 0, err
	}
	page, count = normalizePage(page, count)
	return s.repo.ListMountedDevices(nil, &groupID, page, count, query, protocol, status)
}

func (s *Service) mountDevices(regionID, groupID *int64, deviceIDs []int64) error {
	ids := dedupePositive(deviceIDs)
	if len(ids) == 0 {
		return ErrNoDevices
	}
	n, err := s.repo.CountDevicesByIDs(ids)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return ErrDeviceNotFound
	}
	return s.repo.Mount(regionID, groupID, domcatalog.TargetDevice, ids, s.now().Format(timeLayout))
}

func (s *Service) unmountDevices(regionID, groupID *int64, deviceIDs []int64) error {
	ids := dedupePositive(deviceIDs)
	if len(ids) == 0 {
		return ErrNoDevices
	}
	return s.repo.Unmount(regionID, groupID, domcatalog.TargetDevice, ids)
}

// ---------------- 区划编码映射 ----------------

func (s *Service) ListMappings() ([]*domcatalog.RegionCodeMapping, error) {
	return s.repo.ListMappings()
}

func (s *Service) UpsertMappingByCode(regionCode, gbCode string) error {
	regionCode = strings.TrimSpace(regionCode)
	gbCode = strings.TrimSpace(gbCode)
	if regionCode == "" {
		return errors.New("区划编码不能为空")
	}
	if len(gbCode) != 20 || !isDigits(gbCode) {
		return errors.New("对外国标码必须为 20 位数字")
	}
	reg, err := s.repo.GetRegionByCode(regionCode)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	return s.repo.UpsertMapping(reg.ID, gbCode, s.now().Format(timeLayout))
}

func (s *Service) DeleteMapping(regionID int64) error {
	return s.repo.DeleteMapping(regionID)
}

// ---------------- 辅助 ----------------

// validateNode 区划节点：名称与区划编码均必填（编码由前端按国标层级选/拼，不由后端生成）。
func (s *Service) validateNode(in NodeInput) (code, name string, err error) {
	code = strings.TrimSpace(in.Code)
	name = strings.TrimSpace(in.Name)
	if name == "" {
		return "", "", ErrNameRequired
	}
	if code == "" {
		return "", "", ErrCodeRequired
	}
	if len(code) > 20 {
		return "", "", errors.New("编码不能超过 20 个字符")
	}
	return code, name, nil
}

func (s *Service) validateName(in NodeInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return "", ErrNameRequired
	}
	return name, nil
}

// validateGroupCode 业务分组编码即 20 位国标节点码（级联时作为 215/216 节点 DeviceID）。
func validateGroupCode(code string) error {
	if len(code) != 20 || !isDigits(code) {
		return errors.New("国标节点编码必须为 20 位数字")
	}
	return nil
}

// resolveNewGroupCode 新建分组编码：留空自动生成 20 位唯一码。
func (s *Service) resolveNewGroupCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if code != "" {
		if err := validateGroupCode(code); err != nil {
			return "", err
		}
		exist, err := s.repo.GetGroupByCode(code)
		if err != nil {
			return "", err
		}
		if exist != nil {
			return "", ErrCodeExists
		}
		return code, nil
	}
	return s.genGroupCode()
}

// genGroupCode 生成 20 位国标节点码（前缀 215 + 17 位序列，避开真实国标设备码）。
func (s *Service) genGroupCode() (string, error) {
	base := s.now().UnixNano()
	for i := int64(0); i < 8; i++ {
		seq := (base + i) % 100000000000000000 // 17 位
		cand := fmt.Sprintf("215%017d", seq)
		exist, err := s.repo.GetGroupByCode(cand)
		if err != nil {
			return "", err
		}
		if exist == nil {
			return cand, nil
		}
	}
	return "", errors.New("生成分组编码失败，请重试")
}

func (s *Service) ensureRegion(id int64) error {
	reg, err := s.repo.GetRegion(id)
	if err != nil {
		return err
	}
	if reg == nil {
		return ErrRegionNotFound
	}
	return nil
}

func (s *Service) ensureGroup(id int64) error {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		return err
	}
	if g == nil {
		return ErrGroupNotFound
	}
	return nil
}

func normalizePage(page, count int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 || count > 200 {
		count = 15
	}
	return page, count
}

func dedupePositive(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isDupKey(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "1062")
}
