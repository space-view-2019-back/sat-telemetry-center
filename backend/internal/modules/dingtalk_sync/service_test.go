package dingtalk_sync

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/modules/auth"
)

// newTestDB 用 sqlmock 构造 *sqlx.DB。
func newTestDB(t *testing.T) (*sqlx.DB, sqlmock.Sqlmock) {
	t.Helper()
	rawDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("sqlmock new: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	return sqlx.NewDb(rawDB, "postgres"), mock
}

func TestListDepartments_MapsNullParentID(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewRepository(db)
	rows := sqlmock.NewRows([]string{
		"id", "ding_dept_id", "name", "parent_ding_dept_id", "parent_id",
		"level", "order_num", "status", "created_at", "updated_at", "deleted_at",
	}).AddRow(1, 100, "工程", 0, nil, 1, 0, 1, time.Now(), time.Now(), nil)
	mock.ExpectQuery(`SELECT id, ding_dept_id, name, parent_ding_dept_id, parent_id, level, order_num,
		        status, created_at, updated_at, deleted_at
		   FROM departments
		  WHERE deleted_at IS NULL
		  ORDER BY ding_dept_id ASC`).WillReturnRows(rows)

	svc := NewService(repo, &fakeDing{}, nil, nil)
	list, err := svc.ListDepartments(context.Background(), true)
	if err != nil {
		t.Fatalf("ListDepartments: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 got %d", len(list))
	}
	if list[0].ParentID != nil {
		t.Errorf("ParentID should be nil, got %v", *list[0].ParentID)
	}
}

func TestListLogs_RejectsInvalidStatus(t *testing.T) {
	db, _ := newTestDB(t)
	repo := NewRepository(db)
	svc := NewService(repo, &fakeDing{}, nil, nil)
	_, err := svc.ListLogs(context.Background(), ListLogsReq{Status: "bogus"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListLogs_RejectsInvalidSyncType(t *testing.T) {
	db, _ := newTestDB(t)
	repo := NewRepository(db)
	svc := NewService(repo, &fakeDing{}, nil, nil)
	_, err := svc.ListLogs(context.Background(), ListLogsReq{SyncType: "bogus"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStatus_Running(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewRepository(db)
	mock.ExpectQuery(`SELECT COUNT(1) FROM dingtalk_sync_logs WHERE status = 'running'`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT id, sync_type, status, start_at, end_at,
		        total_departments, synced_departments, failed_departments,
		        total_users, synced_users, failed_users, deactivated_users,
		        error_message, details, created_at
		   FROM dingtalk_sync_logs
		  WHERE status = 'success'
		  ORDER BY id DESC LIMIT 1`).
		WillReturnError(sql.ErrNoRows)

	svc := NewService(repo, &fakeDing{}, nil, nil)
	st, err := svc.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.IsRunning {
		t.Errorf("IsRunning should be true")
	}
}

// fakeDing 最小化实现，避免调用真实 HTTP。
type fakeDing struct{}

func (f *fakeDing) ListAllDepartments(_ context.Context) ([]auth.DingDept, error) {
	return nil, nil
}
func (f *fakeDing) ListDeptUsers(_ context.Context, _ int64, _, _ int) ([]auth.DingUser, int, bool, error) {
	return nil, 0, false, nil
}
func (f *fakeDing) GetUserDetail(_ context.Context, _ string) (*auth.DingUser, error) {
	return nil, nil
}
