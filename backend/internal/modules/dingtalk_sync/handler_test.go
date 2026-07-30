package dingtalk_sync

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
)

func newTestRouter(h *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("/api/v1")
	h.Register(g)
	return r
}

func TestListLogs_RejectsPageSizeOver100(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewRepository(db)
	// 服务层先校验通过后再去 DB；这里校验为 page_size 默认 20，DB 预期 SELECT
	mock.ExpectQuery(`SELECT COUNT(1) FROM dingtalk_sync_logs WHERE 1=1`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT id, sync_type, status, start_at, end_at,
		        total_departments, synced_departments, failed_departments,
		        total_users, synced_users, failed_users, deactivated_users,
		        error_message, details, created_at
	              FROM dingtalk_sync_logs WHERE 1=1
	          ORDER BY id DESC
	             LIMIT $1 OFFSET $2`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "sync_type", "status", "start_at", "end_at",
			"total_departments", "synced_departments", "failed_departments",
			"total_users", "synced_users", "failed_users", "deactivated_users",
			"error_message", "details", "created_at",
		}))

	svc := NewService(repo, &fakeDing{}, nil, nil)
	r := newTestRouter(NewHandler(svc))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/dingtalk-sync/logs?page_size=10000", nil)
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("want 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			PageSize int   `json:"page_size"`
			List     []any `json:"list"`
			Total    int64 `json:"total"`
			Page     int   `json:"page"`
		} `json:"data"`
	}
	if err := json.NewDecoder(bytes.NewReader(w.Body.Bytes())).Decode(&resp); err != nil {
		t.Fatalf("decode: %v body=%s", err, w.Body.String())
	}
	if resp.Data.PageSize != 20 {
		t.Errorf("page_size default to 20 expected, got %d", resp.Data.PageSize)
	}
}

func TestListLogs_RejectsInvalidStatusParam(t *testing.T) {
	db, _ := newTestDB(t)
	repo := NewRepository(db)
	svc := NewService(repo, &fakeDing{}, nil, nil)
	r := newTestRouter(NewHandler(svc))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/dingtalk-sync/logs?status=bogus", nil)
	r.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("want 400, got %d", w.Code)
	}
}

func TestListUserDepartments_RejectsInvalidID(t *testing.T) {
	db, _ := newTestDB(t)
	repo := NewRepository(db)
	svc := NewService(repo, &fakeDing{}, nil, nil)
	r := newTestRouter(NewHandler(svc))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/dingtalk-sync/users/abc/departments", nil)
	r.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatalf("want 400, got %d", w.Code)
	}
}

func TestListUserDepartments_ValidID(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewRepository(db)
	mock.ExpectQuery(`SELECT d.id, d.ding_dept_id, d.name, d.parent_ding_dept_id, d.parent_id, d.level,
		        d.order_num, d.status, d.created_at, d.updated_at, d.deleted_at
		   FROM user_departments ud
		   JOIN departments d ON d.id = ud.department_id
		  WHERE ud.user_id = $1 AND d.deleted_at IS NULL
		  ORDER BY d.ding_dept_id ASC`).
		WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ding_dept_id", "name", "parent_ding_dept_id", "parent_id",
			"level", "order_num", "status", "created_at", "updated_at", "deleted_at",
		}))

	svc := NewService(repo, &fakeDing{}, nil, nil)
	r := newTestRouter(NewHandler(svc))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/dingtalk-sync/users/42/departments", nil)
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("want 200, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "\"list\":") {
		t.Errorf("response missing list field: %s", w.Body.String())
	}
}

func TestTrigger_ConflictWhenRunning(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewRepository(db)
	mock.ExpectQuery(`SELECT pg_try_advisory_lock($1)`).
		WithArgs(int64(SyncLockKey)).
		WillReturnRows(sqlmock.NewRows([]string{"pg_try_advisory_lock"}).AddRow(false))

	svc := NewService(repo, &fakeDing{}, nil, nil)
	r := newTestRouter(NewHandler(svc))
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/dingtalk-sync/trigger", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("want 409, got %d body=%s", w.Code, w.Body.String())
	}
}
