package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/model"
)

func TestRegisterAllowsEmailUsernameAndReportsValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	common.SQLitePath = filepath.Join(t.TempDir(), "test.db")
	model.InitDB()
	model.InitLogDB()
	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	oldRegister, oldPasswordRegister, oldEmailVerification := config.RegisterEnabled, config.PasswordRegisterEnabled, config.EmailVerificationEnabled
	t.Cleanup(func() {
		config.RegisterEnabled, config.PasswordRegisterEnabled, config.EmailVerificationEnabled = oldRegister, oldPasswordRegister, oldEmailVerification
	})
	config.RegisterEnabled = true
	config.PasswordRegisterEnabled = true
	config.EmailVerificationEnabled = false

	register := func(username, password string) (bool, string) {
		body, _ := json.Marshal(map[string]string{"username": username, "password": password})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/register", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		Register(c)
		var resp struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v body=%s", err, w.Body.String())
		}
		return resp.Success, resp.Message
	}

	// 邮箱作为用户名（超过原 12 字符限制）应可注册
	if ok, msg := register("testuser1234@163.com", "password123"); !ok {
		t.Fatalf("email username should be allowed, got: %s", msg)
	}

	// 用户名过长返回具体提示
	if ok, msg := register(strings.Repeat("a", 60)+"@163.com", "password123"); ok || msg != "用户名长度不能超过 64 个字符" {
		t.Errorf("long username: ok=%v msg=%q", ok, msg)
	}
	// 密码长度越界返回具体提示
	if ok, msg := register("shortpass-user", "1234567"); ok || msg != "密码长度需为 8-20 位" {
		t.Errorf("short password: ok=%v msg=%q", ok, msg)
	}
	if ok, msg := register("longpass-user", strings.Repeat("p", 21)); ok || msg != "密码长度需为 8-20 位" {
		t.Errorf("long password: ok=%v msg=%q", ok, msg)
	}
}
