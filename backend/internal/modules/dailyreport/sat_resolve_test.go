package dailyreport

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// 复现：前端把 PG b_satellite.id 写入 parentGUID，判读库只有 SATELITE_GUID/SERIALNUM/CODE。
func TestResolveSatIDs_BySatCodeWhenParentIsPGID(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	pgID := int64(138396086833281032)
	wantGUID := int64(8630451438642667520)
	wantSerial := int64(1835010)
	name := "中移03星地检"
	code := "CMCC_03_WX002"
	empty := sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"})

	mock.ExpectQuery(`SATELITE_GUID`).WithArgs(pgID).WillReturnRows(empty)
	mock.ExpectQuery(`SATELITE_SERIALNUM`).WithArgs(pgID).WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}))
	mock.ExpectQuery(`PARENT_GUID`).WithArgs(pgID, name).WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}))
	mock.ExpectQuery(`SATELITE_CODE`).WithArgs(code).
		WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}).
			AddRow(wantGUID, wantSerial, name))

	out, err := resolveSatIDs(db, "138396086833281032", name, code)
	if err != nil {
		t.Fatalf("resolveSatIDs: %v", err)
	}
	if out.JudgeParentGUID != wantGUID {
		t.Fatalf("JudgeParentGUID=%d want %d", out.JudgeParentGUID, wantGUID)
	}
	if out.TDSatID != "1835010" {
		t.Fatalf("TDSatID=%s want 1835010", out.TDSatID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestResolveSatIDs_ByNameWhenCodeEmpty(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	pgID := int64(138396086833281032)
	wantGUID := int64(8630451438642667520)
	wantSerial := int64(1835010)
	name := "中移03星地检"

	mock.ExpectQuery(`SATELITE_GUID`).WithArgs(pgID).
		WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}))
	mock.ExpectQuery(`SATELITE_SERIALNUM`).WithArgs(pgID).
		WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}))
	mock.ExpectQuery(`PARENT_GUID`).WithArgs(pgID, name).
		WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}))
	mock.ExpectQuery(`SATELITE_NAME`).WithArgs(name).
		WillReturnRows(sqlmock.NewRows([]string{"SATELITE_GUID", "SATELITE_SERIALNUM", "SATELITE_NAME"}).
			AddRow(wantGUID, wantSerial, name))

	out, err := resolveSatIDs(db, "138396086833281032", name, "")
	if err != nil {
		t.Fatalf("resolveSatIDs: %v", err)
	}
	if out.JudgeParentGUID != wantGUID || out.TDSatID != "1835010" {
		t.Fatalf("got guid=%d serial=%s", out.JudgeParentGUID, out.TDSatID)
	}
}
