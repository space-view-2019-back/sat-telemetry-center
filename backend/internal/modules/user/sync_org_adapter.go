package user

import (
	"context"

	"sat-telemetry-eval/backend/internal/modules/dingtalk_sync"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// SyncOrgDelegator 让 user 模块在不直接依赖 dingtalk_sync 具体实现的前提下，
// 把旧的 SyncOrg 委托给完整的同步服务。
type SyncOrgDelegator interface {
	Trigger(ctx context.Context) error
}

// NewSyncOrgAdapter 构造一个 SyncOrgDelegator。
func NewSyncOrgAdapter(svc *dingtalk_sync.Service) SyncOrgDelegator {
	if svc == nil {
		return &noopDelegator{}
	}
	return &delegator{svc: svc}
}

type delegator struct{ svc *dingtalk_sync.Service }

func (d *delegator) Trigger(ctx context.Context) error {
	if d.svc == nil {
		return apperrors.New(apperrors.CodeInternal, "同步服务未配置")
	}
	return d.svc.Trigger(ctx)
}

type noopDelegator struct{}

func (n *noopDelegator) Trigger(_ context.Context) error {
	return apperrors.New(apperrors.CodeInternal, "同步服务未配置")
}
