// Package storage 抽象图片对象的存放位置：本地磁盘或七牛云对象存储。
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"folio/server/config"

	"github.com/qiniu/go-sdk/v7/auth"
	"github.com/qiniu/go-sdk/v7/storage"
)

type Object struct {
	Provider string
	Key      string
	URL      string
}

type Storage interface {
	Provider() string
	Put(ctx context.Context, key string, data []byte, mime string) (Object, error)
	Delete(ctx context.Context, key string) error
	URL(key string) string
}

// Manager 始终保留本地存储，用于读取/删除旧图片；active 决定新图片写到哪里。
type Manager struct {
	mu     sync.RWMutex
	active string
	local  *Local
	qiniu  *Qiniu
}

// New 根据配置创建本地存储管理器。
func New(cfg config.Config) *Manager {
	manager := &Manager{active: "local", local: NewLocal(cfg.UploadDir)}
	manager.configure(cfg)
	return manager
}

// Configure 在后台保存存储设置后立即切换新图片的写入位置。
func (m *Manager) Configure(cfg config.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.configure(cfg)
}

// configure 更新本地与七牛存储的当前配置。
func (m *Manager) configure(cfg config.Config) {
	m.active = "local"
	if cfg.QiniuEnabled() {
		m.qiniu = NewQiniu(cfg)
	} else {
		m.qiniu = nil
	}
	if cfg.StorageProvider == "qiniu" && m.qiniu != nil {
		m.active = "qiniu"
	}
}

// Provider 返回默认存储提供方名称。
func (m *Manager) Provider() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.active
}

// QiniuConfigured 报告七牛存储是否已配置完整。
func (m *Manager) QiniuConfigured() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.qiniu != nil
}

// For 返回指定提供方的存储实现，未知时回退到默认提供方。
func (m *Manager) For(provider string) Storage {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if provider == "qiniu" && m.qiniu != nil {
		return m.qiniu
	}
	return m.local
}

// Put 将数据写入默认存储并返回访问信息。
func (m *Manager) Put(ctx context.Context, key string, data []byte, mime string) (Object, error) {
	return m.PutReader(ctx, key, bytes.NewReader(data), int64(len(data)), mime, nil)
}

// PutReader 按当前配置写入数据流，避免在内存中复制整个附件。
func (m *Manager) PutReader(ctx context.Context, key string, reader io.Reader, size int64, mime string, progress func(total, sent int64)) (Object, error) {
	m.mu.RLock()
	target := m.local.putReader
	if m.active == "qiniu" && m.qiniu != nil {
		target = m.qiniu.putReader
	}
	m.mu.RUnlock()
	return target(ctx, key, reader, size, mime, progress)
}

// Local 把图片写到 FOLIO_UPLOAD_DIR，通过 /uploads 静态访问。
type Local struct {
	dir string
}

// NewLocal 创建指定目录的本地存储。
func NewLocal(dir string) *Local { return &Local{dir: dir} }

// Provider 返回本地存储的提供方名称。
func (l *Local) Provider() string { return "local" }

// URL 返回对象的公开访问地址。
func (l *Local) URL(key string) string {
	return "/uploads/" + strings.TrimLeft(filepath.ToSlash(key), "/")
}

// Put 将数据写入本地目录并返回公开地址。
func (l *Local) Put(ctx context.Context, key string, data []byte, mime string) (Object, error) {
	return l.putReader(ctx, key, bytes.NewReader(data), int64(len(data)), mime, nil)
}

func (l *Local) putReader(_ context.Context, key string, reader io.Reader, size int64, _ string, _ func(int64, int64)) (Object, error) {
	rel, err := safeRelativeKey(key)
	if err != nil {
		return Object{}, err
	}
	full := filepath.Join(l.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return Object{}, fmt.Errorf("创建图片目录失败: %w", err)
	}
	// 只有“已存在的普通文件且大小一致”才跳过写入：同名目录、上次写到一半的
	// 截断文件都不能当成有效缓存，否则数据库会记下一个不可用的 key。
	skip := false
	if info, err := os.Stat(full); err == nil {
		skip = !info.IsDir() && info.Size() == size
	} else if !errors.Is(err, os.ErrNotExist) {
		return Object{}, fmt.Errorf("检查图片文件失败: %w", err)
	}
	if !skip {
		tmp, err := os.CreateTemp(filepath.Dir(full), ".upload-*")
		if err != nil {
			return Object{}, err
		}
		defer os.Remove(tmp.Name())
		n, err := io.Copy(tmp, reader)
		closeErr := tmp.Close()
		if err != nil {
			return Object{}, err
		}
		if closeErr != nil {
			return Object{}, closeErr
		}
		if n != size {
			return Object{}, fmt.Errorf("文件大小不匹配: %d / %d", n, size)
		}
		if err := os.Chmod(tmp.Name(), 0644); err != nil {
			return Object{}, err
		}
		if err := os.Rename(tmp.Name(), full); err != nil {
			return Object{}, err
		}

	}
	return Object{Provider: "local", Key: rel, URL: l.URL(rel)}, nil
}

// Delete 删除指定对象，不存在时视为成功。
func (l *Local) Delete(_ context.Context, key string) error {
	rel, err := safeRelativeKey(key)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(l.dir, filepath.FromSlash(rel)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Qiniu 把图片上传到七牛云，返回自定义域名或私有空间签名 URL。
type Qiniu struct {
	accessKey string
	secretKey string
	bucket    string
	domain    string
	regionID  string
	prefix    string

	mu    sync.Mutex
	cfg   *storage.Config
	mac   *auth.Credentials
	ready bool
	err   error
	errAt time.Time

	// 仅测试时覆盖上传入口，生产环境使用区域解析出的入口。
	upHost string
}

// qiniuErrTTL 是区域解析失败的缓存时长：短暂缓存避免每次请求都打网络，
// 过期后重新尝试，不会因为一次抖动永久不可用。
const qiniuErrTTL = 30 * time.Second

// NewQiniu 根据配置创建七牛存储客户端。
func NewQiniu(cfg config.Config) *Qiniu {
	domain := strings.TrimRight(strings.TrimSpace(cfg.QiniuDomain), "/")
	if domain != "" && !strings.HasPrefix(domain, "http://") && !strings.HasPrefix(domain, "https://") {
		domain = "https://" + domain
	}
	accessKey := strings.TrimSpace(cfg.QiniuAccessKey)
	secretKey := strings.TrimSpace(cfg.QiniuSecretKey)
	return &Qiniu{
		accessKey: accessKey,
		secretKey: secretKey,
		bucket:    strings.TrimSpace(cfg.QiniuBucket),
		domain:    domain,
		regionID:  strings.TrimSpace(cfg.QiniuRegion),
		prefix:    strings.Trim(strings.TrimSpace(cfg.QiniuPrefix), "/"),
		mac:       auth.New(accessKey, secretKey),
	}
}

// Provider 返回七牛存储的提供方名称。
func (q *Qiniu) Provider() string { return "qiniu" }

// objectKey 为目标对象键拼接存储前缀。
func (q *Qiniu) objectKey(key string) string {
	key = strings.TrimLeft(filepath.ToSlash(key), "/")
	if q.prefix == "" {
		return key
	}
	return q.prefix + "/" + key
}

// resolveKey 统一 Put/URL/Delete 的 key 口径：传不传 prefix 都能指向同一个对象。
// Put 内部会加 prefix，而调用方可能持久化的是拼好的 Object.Key，两种形式都要能用。
func (q *Qiniu) resolveKey(key string) string {
	key = strings.TrimLeft(filepath.ToSlash(key), "/")
	if key == "" {
		return ""
	}
	if q.prefix == "" || strings.HasPrefix(key, q.prefix+"/") {
		return key
	}
	return q.prefix + "/" + key
}

// URL 返回七牛对象的公开访问地址。
func (q *Qiniu) URL(key string) string {
	key = q.resolveKey(key)
	if key == "" {
		return ""
	}
	return strings.TrimRight(q.domain, "/") + "/" + key
}

// ensure 懒初始化七牛客户端并校验必要配置。
func (q *Qiniu) ensure() error {
	q.mu.Lock()
	if q.ready {
		q.mu.Unlock()
		return nil
	}
	if q.err != nil && time.Since(q.errAt) < qiniuErrTTL {
		err := q.err
		q.mu.Unlock()
		return err
	}
	q.mu.Unlock()

	// 区域解析可能是一次 10s+ 的网络调用，放在锁外，避免拖住其他请求。
	region, err := q.resolveRegion()
	if err != nil {
		q.mu.Lock()
		q.err = err
		q.errAt = time.Now()
		q.mu.Unlock()
		return err
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.ready {
		q.cfg = &storage.Config{Region: &region, UseHTTPS: true, UpHost: q.upHost}
		q.ready = true
		q.err = nil
	}
	return nil
}

// resolveRegion 解析七牛区域；可能触发网络请求，调用方不要持有 q.mu。
func (q *Qiniu) resolveRegion() (storage.Region, error) {
	if q.regionID != "" {
		resolved, ok := storage.GetRegionByID(storage.RegionID(q.regionID))
		if !ok {
			return storage.Region{}, fmt.Errorf("未知的七牛区域 %q（可选 z0、cn-east-2、z1、z2、na0、as0）", q.regionID)
		}
		return resolved, nil
	}
	resolved, err := storage.GetRegion(q.accessKey, q.bucket)
	if err != nil {
		return storage.Region{}, fmt.Errorf("自动获取七牛区域失败，请配置 FOLIO_QINIU_REGION: %w", err)
	}
	return *resolved, nil
}

// Put 上传对象到七牛并返回访问信息。
func (q *Qiniu) Put(ctx context.Context, key string, data []byte, mime string) (Object, error) {
	return q.putReader(ctx, key, bytes.NewReader(data), int64(len(data)), mime, nil)
}

func (q *Qiniu) putReader(ctx context.Context, key string, reader io.Reader, size int64, mime string, progress func(total, sent int64)) (Object, error) {
	if err := q.ensure(); err != nil {
		return Object{}, err
	}
	objectKey := q.objectKey(key)
	policy := storage.PutPolicy{
		Scope:   q.bucket + ":" + objectKey,
		Expires: uint64(time.Now().Add(time.Hour).Unix()),
	}
	upToken := policy.UploadToken(q.mac)
	uploader := storage.NewFormUploader(q.cfg)
	ret := storage.PutRet{}
	extra := &storage.PutExtra{MimeType: mime, OnProgress: progress}
	if err := uploader.Put(ctx, &ret, upToken, objectKey, reader, size, extra); err != nil {
		return Object{}, fmt.Errorf("上传到七牛失败: %w", err)
	}
	return Object{Provider: "qiniu", Key: objectKey, URL: q.URL(objectKey)}, nil
}

// Probe 上传并删除一个临时文件，验证密钥、空间和写入权限。
func (q *Qiniu) Probe(ctx context.Context) error {
	key := fmt.Sprintf(".folio-probe-%d.txt", time.Now().UnixNano())
	object, err := q.Put(ctx, key, []byte("folio storage probe"), "text/plain")
	if err != nil {
		return err
	}
	if err := q.Delete(ctx, object.Key); err != nil {
		return fmt.Errorf("测试文件上传成功但清理失败: %w", err)
	}
	return nil
}

// Delete 从七牛删除指定对象。
func (q *Qiniu) Delete(ctx context.Context, key string) error {
	if err := q.ensure(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		// 七牛 SDK v7.29 的 Delete 不接受 context，只能在这里尽早放弃。
		return err
	}
	manager := storage.NewBucketManager(q.mac, q.cfg)
	err := manager.Delete(q.bucket, q.resolveKey(key))
	if err == nil {
		return nil
	}
	var qerr *storage.ErrorInfo
	if errors.As(err, &qerr) && qerr.Code == 612 {
		return nil
	}
	return err
}

// safeRelativeKey 规范化并校验相对对象键，拒绝路径穿越。
func safeRelativeKey(key string) (string, error) {
	rel := filepath.ToSlash(strings.TrimLeft(strings.TrimSpace(key), "/"))
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", errors.New("非法的图片路径")
	}
	return clean, nil
}
