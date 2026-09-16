package main

import (
	"fmt"
	"time"
)

func main() {
	// 用户查询参数
	startStr := "2026-07-28T07:37:02.170Z"
	endStr := "2026-08-04T07:37:02.170Z"
	start, _ := time.Parse(time.RFC3339Nano, startStr)
	end, _ := time.Parse(time.RFC3339Nano, endStr)
	fmt.Printf("解析后 start = %s\n", start)
	fmt.Printf("解析后 end   = %s\n", end)
	fmt.Printf("start.UTC() = %s\n", start.UTC().Format("2006-01-02 15:04:05.000"))
	fmt.Printf("end.UTC()   = %s\n", end.UTC().Format("2006-01-02 15:04:05.000"))

	tableFull := "space_fusion_satellite.t_frame_data_137141629898225672"
	sqlText := fmt.Sprintf(
		"SELECT COUNT(1) FROM %s WHERE insert_time >= '%s' AND insert_time <= '%s';",
		tableFull,
		start.UTC().Format("2006-01-02 15:04:05.000"),
		end.UTC().Format("2006-01-02 15:04:05.000"),
	)
	fmt.Printf("\n实际 SQL:\n%s\n", sqlText)
}
