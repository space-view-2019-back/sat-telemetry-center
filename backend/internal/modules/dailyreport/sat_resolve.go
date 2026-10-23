package dailyreport

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// satIDs 判读库与过程库使用的两套卫星标识
type satIDs struct {
	// JudgeParentGUID G_SATELITE.SATELITE_GUID（B_JUDGE.PARENT_GUID / param-rules）
	JudgeParentGUID int64
	// TDSatID TDengine s_paradata.satellite_id TAG（= SATELITE_SERIALNUM）
	TDSatID string
	Name    string
}

// resolveSatIDs 将配置中的 parentGUID 解析为判读 GUID + TD serial。
// parentGUID 可能是：卫星 GUID、SERIALNUM、误存的批次 GUID，或误存的 PG b_satellite.id。
// satCode 对应 G_SATELITE.SATELITE_CODE（前端常把 platform/satellites.satelliteCode 写入 styleCode）。
//
// judgeDB：本模块内置的判读库 SQL Server 连接（由 app.go 注入）。
// 若 judgeDB == nil 则走兜底逻辑，假设 PARENT_GUID 已是 SERIALNUM。
func resolveSatIDs(judgeDB *sql.DB, parentGUID, satelliteName, satCode string) (*satIDs, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(parentGUID), 10, 64)
	if err != nil || id == 0 {
		return nil, fmt.Errorf("parentGUID 格式错误: %s", parentGUID)
	}
	if judgeDB == nil {
		// 未注入判读库：原样透传（TD 若存的是 serial 且配置也是 serial 仍可用）
		return &satIDs{JudgeParentGUID: id, TDSatID: strconv.FormatInt(id, 10)}, nil
	}

	if out, ok := lookupSat(judgeDB, `
		SELECT SATELITE_GUID, SATELITE_SERIALNUM, SATELITE_NAME
		FROM G_SATELITE WHERE SATELITE_GUID = @p1`, id); ok {
		return out, nil
	}
	if out, ok := lookupSat(judgeDB, `
		SELECT SATELITE_GUID, SATELITE_SERIALNUM, SATELITE_NAME
		FROM G_SATELITE WHERE SATELITE_SERIALNUM = @p1`, id); ok {
		return out, nil
	}

	name := strings.TrimSpace(satelliteName)
	code := strings.TrimSpace(satCode)

	// 误存批次 GUID：按配置上的卫星名在该批次下定位
	if name != "" {
		if out, ok := lookupSat(judgeDB, `
			SELECT SATELITE_GUID, SATELITE_SERIALNUM, SATELITE_NAME
			FROM G_SATELITE WHERE PARENT_GUID = @p1 AND SATELITE_NAME = @p2`, id, name); ok {
			return out, nil
		}
	}

	// 前端用 platform/satellites 的 PG id 当 parentGUID：按卫星编码 / 名称兜底
	if code != "" {
		if out, ok := lookupSat(judgeDB, `
			SELECT SATELITE_GUID, SATELITE_SERIALNUM, SATELITE_NAME
			FROM G_SATELITE WHERE SATELITE_CODE = @p1`, code); ok {
			return out, nil
		}
	}
	if name != "" {
		if out, ok := lookupSat(judgeDB, `
			SELECT SATELITE_GUID, SATELITE_SERIALNUM, SATELITE_NAME
			FROM G_SATELITE WHERE SATELITE_NAME = @p1`, name); ok {
			return out, nil
		}
	}

	return nil, fmt.Errorf("无法解析卫星标识 parentGUID=%s name=%q code=%q（需为 SATELITE_GUID / SERIALNUM / SATELITE_CODE）", parentGUID, satelliteName, satCode)
}

func lookupSat(db *sql.DB, query string, args ...any) (*satIDs, bool) {
	var guid, serial int64
	var name string
	err := db.QueryRow(query, args...).Scan(&guid, &serial, &name)
	if err == sql.ErrNoRows {
		return nil, false
	}
	if err != nil {
		return nil, false
	}
	if guid == 0 || serial == 0 {
		return nil, false
	}
	return &satIDs{
		JudgeParentGUID: guid,
		TDSatID:         strconv.FormatInt(serial, 10),
		Name:            name,
	}, true
}
