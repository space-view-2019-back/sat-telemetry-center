package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type TokenResp struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
}

type DepListResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  []struct {
		DeptID         int64  `json:"dept_id"`
		Name           string `json:"name"`
		ParentID       int64  `json:"parentid"`
		Order          int    `json:"order"`
		SourceIdentifier string `json:"source_identifier"`
	} `json:"result"`
}

type SubIdListResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  struct {
		DeptIDs []int64 `json:"dept_id_list"`
	} `json:"result"`
}

func main() {
	appKey := "dingdvybe7yf9crstz7c"
	appSecret := "p1EMToxBpDQ8u5DgDQKa1uvOPDQ9vnQZZsA9D9PS6ztxvdLXEl0vSrmF11vFVvHx"
	if v := os.Getenv("DINGTALK_APP_KEY"); v != "" {
		appKey = v
	}
	if v := os.Getenv("DINGTALK_APP_SECRET"); v != "" {
		appSecret = v
	}
	tokURL := fmt.Sprintf("https://oapi.dingtalk.com/gettoken?appkey=%s&appsecret=%s", appKey, appSecret)
	resp, _ := http.Get(tokURL)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var t TokenResp
	_ = json.Unmarshal(raw, &t)
	tok := t.AccessToken
	fmt.Println("token ok")

	httpClient := &http.Client{Timeout: 10 * time.Second}

	test := func(label, url, body string) {
		fmt.Printf("\n[%s] body=%s\n", label, body)
		req, _ := http.NewRequest("POST", url+"access_token="+tok, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		r, err := httpClient.Do(req)
		if err != nil {
			fmt.Println("  err:", err)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		r.Body.Close()
		fmt.Println("  raw:", string(raw))
	}

	// 1. /topapi/v2/department/subs (新接口名？)
	test("subs endpoint", "https://oapi.dingtalk.com/topapi/v2/department/subs?",
		`{"lang":"zh_CN","id":1}`)

	// 2. /topapi/v2/department/simplelist
	test("simplelist endpoint", "https://oapi.dingtalk.com/topapi/v2/department/simplelist?",
		`{"lang":"zh_CN","id":1}`)

	// 3. /topapi/v2/department/sub_dept_ids  (返回子部门 ID 列表，不含名字)
	test("sub_dept_ids endpoint", "https://oapi.dingtalk.com/topapi/v2/department/sub_dept_ids?",
		`{"lang":"zh_CN","id":1}`)

	// 4. /topapi/v2/department/listsub_ids
	test("listsub_ids endpoint", "https://oapi.dingtalk.com/topapi/v2/department/listsub_ids?",
		`{"lang":"zh_CN","id":1}`)

	// 5. 用 dingtalk oapi v1.0 老接口
	test("v1 list endpoint", "https://oapi.dingtalk.com/department/list?",
		``)

	// 6. 用 listsub 在指定部门 ID 拉（应该是 93998580 公司领导的子部门）
	test("listsub id=公司领导", "https://oapi.dingtalk.com/topapi/v2/department/listsub?",
		`{"lang":"zh_CN","id":93998580,"fetch_child":false}`)

	// 7. 用 listsub 拉 办公室
	test("listsub id=办公室", "https://oapi.dingtalk.com/topapi/v2/department/listsub?",
		`{"lang":"zh_CN","id":94069480,"fetch_child":false}`)

	// 8. 用 listsub 拉 市场经营部
	test("listsub id=市场经营部", "https://oapi.dingtalk.com/topapi/v2/department/listsub?",
		`{"lang":"zh_CN","id":93928684,"fetch_child":false}`)

	// 9. 用 listsub 拉 "其他（外部人员）" 399159013
	test("listsub id=其他(外部人员)", "https://oapi.dingtalk.com/topapi/v2/department/listsub?",
		`{"lang":"zh_CN","id":399159013,"fetch_child":false}`)
}
