package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/mojocn/base64Captcha"

	"sat-telemetry-eval/backend/internal/platform/redisx"
)

// CaptchaStore 图形验证码存储（Redis）。
//
// 流程：用户访问 /auth/captcha 生成 captcha_id + image_base64 + 答案(写入 Redis)；
// 登录时携带 captcha_id + captcha_code 校验，校验成功后 DEL key，避免重放。
type CaptchaStore struct {
	rdb *redisx.Client
	cfg CaptchaStoreConfig
	cap *base64Captcha.Captcha
}

// CaptchaStoreConfig 验证码存储相关配置。
type CaptchaStoreConfig struct {
	Enabled bool
	TTL     time.Duration
	Length  int
	Width   int
	Height  int
}

// NewCaptchaStore 创建图形验证码存储。
func NewCaptchaStore(rdb *redisx.Client, cfg CaptchaStoreConfig) *CaptchaStore {
	if cfg.TTL <= 0 {
		cfg.TTL = 5 * time.Minute
	}
	if cfg.Length <= 0 {
		cfg.Length = 4
	}
	if cfg.Width <= 0 {
		cfg.Width = 160
	}
	if cfg.Height <= 0 {
		cfg.Height = 48
	}
	driver := base64Captcha.NewDriverDigit(cfg.Height, cfg.Width, cfg.Length, 0.7, 80)
	// 直接使用内存 Store，避免 base64Captcha 缓存
	return &CaptchaStore{
		rdb: rdb,
		cfg: cfg,
		cap: base64Captcha.NewCaptcha(driver, base64Captcha.DefaultMemStore),
	}
}

// CaptchaResp 验证码响应。
type CaptchaResp struct {
	CaptchaID   string `json:"captcha_id"`
	ImageBase64 string `json:"image_base64"`
}

// captchaKey Redis key。
func captchaKey(id string) string { return "captcha:" + id }

// Generate 生成一组图形验证码。
//
// base64Captcha v1.3.x 的 Generate 内部已经将答案写入 store.Set(id, answer)，
// 我们绕过 store 直接走 Redis；这里通过生成后立刻 Verify 取出答案。
func (s *CaptchaStore) Generate(ctx context.Context) (*CaptchaResp, error) {
	if !s.cfg.Enabled {
		return nil, errors.New("captcha disabled")
	}
	id, b64, err := s.cap.Generate()
	if err != nil {
		return nil, fmt.Errorf("generate captcha: %w", err)
	}
	if id == "" {
		return nil, errors.New("generate captcha failed")
	}
	// 从 store 中读取答案（base64Captcha 自带内存 store 默认实现）
	answer := s.cap.Store.Get(id, false)
	if answer == "" {
		return nil, errors.New("generate captcha failed")
	}
	if err := s.rdb.Set(ctx, captchaKey(id), answer, s.cfg.TTL).Err(); err != nil {
		return nil, fmt.Errorf("store captcha: %w", err)
	}
	return &CaptchaResp{CaptchaID: id, ImageBase64: b64}, nil
}

// Verify 校验并销毁验证码。返回 nil 表示通过；errors.New 携带错误原因。
func (s *CaptchaStore) Verify(ctx context.Context, id, answer string) error {
	if id == "" || answer == "" {
		return errors.New("captcha required")
	}
	key := captchaKey(id)
	stored, err := s.rdb.Get(ctx, key).Result()
	if err != nil {
		return errors.New("captcha expired or not found")
	}
	// 一次性使用：立即删除
	_ = s.rdb.Del(ctx, key).Err()
	if stored != answer {
		return errors.New("captcha mismatch")
	}
	return nil
}

// NewCaptchaID 生成全局唯一 captcha id。
func NewCaptchaID() string {
	return uuid.NewString()
}