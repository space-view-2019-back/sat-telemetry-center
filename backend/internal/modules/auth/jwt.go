package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// HashPassword 使用 bcrypt 哈希密码。
func HashPassword(plain string) (string, error) {
	if plain == "" {
		return "", errors.New("empty password")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckPassword 校验密码。
func CheckPassword(hash, plain string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Claims 是 JWT 声明。
//
// jti 用于 JWT 黑名单（精确吊销单个 token）；
// ver 与 users.token_version 对齐，用于「禁用 / 重置密码」时一次吊销该用户所有会话。
type Claims struct {
	UserID string `json:"uid"`
	Role   string `json:"role"`
	JTI    string `json:"jti,omitempty"`
	Ver    int64  `json:"ver,omitempty"`
	jwt.RegisteredClaims
}

// IssueToken 签发 JWT。
func IssueToken(secret, issuer, userID, role string, ver int64, ttl time.Duration) (string, *Claims, error) {
	now := time.Now()
	c := &Claims{
		UserID: userID,
		Role:   role,
		Ver:    ver,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			ID:        strconv.FormatInt(now.UnixNano(), 10),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	signed, err := t.SignedString([]byte(secret))
	if err != nil {
		return "", nil, err
	}
	c.JTI = c.ID
	return signed, c, nil
}

// ParseToken 解析 JWT。
func ParseToken(secret, tokenStr string) (*Claims, error) {
	c := &Claims{}
	t, err := jwt.ParseWithClaims(tokenStr, c, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	if !t.Valid {
		return nil, errors.New("invalid token")
	}
	if c.JTI == "" {
		c.JTI = c.ID
	}
	return c, nil
}