package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func main() {
	secret := []byte("change-me-in-production")
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"uid":  "137001685183657992",
		"role": "admin",
		"ver":  1,
		"exp":  time.Now().Add(time.Hour).Unix(),
	})
	signed, _ := t.SignedString(secret)

	// 关键字查一个真实存在的用户
	url := "http://127.0.0.1:8001/api/v1/users?page=1&page_size=20&keyword=18611778941"
	req, _ := http.NewRequestWithContext(context.Background(), "GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	resp, _ := http.DefaultClient.Do(req)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("status=%d body=%s\n", resp.StatusCode, string(body))
}