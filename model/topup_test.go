package model

import (
	"path/filepath"
	"testing"

	"github.com/songquanpeng/one-api/common"
)

func setupTopUpTestDB(t *testing.T) *User {
	t.Helper()
	common.SQLitePath = filepath.Join(t.TempDir(), "test.db")
	InitDB()
	// 关闭连接池，否则 Windows 下临时数据库文件无法被清理
	t.Cleanup(func() {
		if sqlDB, err := DB.DB(); err == nil {
			sqlDB.Close()
		}
	})
	user := &User{Username: "topup-test", Password: "test-password"}
	if err := DB.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func TestCompleteTopUpIsIdempotent(t *testing.T) {
	user := setupTopUpTestDB(t)
	topUp, err := CreateTopUp(user.Id, 700, 500000, "alipay")
	if err != nil {
		t.Fatalf("CreateTopUp: %v", err)
	}

	// 首次回调：状态变更 + 加额度
	got, completed, err := CompleteTopUp(topUp.TradeNo)
	if err != nil || !completed {
		t.Fatalf("first CompleteTopUp: completed = %v, err = %v; want true, nil", completed, err)
	}
	if quota, _ := GetUserQuota(user.Id); quota != 500000 {
		t.Fatalf("quota after first callback = %d, want 500000", quota)
	}
	if got.Status != TopUpStatusSuccess || got.CompleteTime == 0 {
		t.Fatalf("order not marked success: %+v", got)
	}

	// 重复回调：幂等，不再加额度
	_, completed, err = CompleteTopUp(topUp.TradeNo)
	if err != nil || completed {
		t.Fatalf("second CompleteTopUp: completed = %v, err = %v; want false, nil", completed, err)
	}
	if quota, _ := GetUserQuota(user.Id); quota != 500000 {
		t.Fatalf("quota after duplicate callback = %d, want 500000", quota)
	}
}

func TestCompleteTopUpUnknownOrder(t *testing.T) {
	setupTopUpTestDB(t)
	if _, _, err := CompleteTopUp("no-such-order"); err == nil {
		t.Fatal("CompleteTopUp with unknown order: err = nil, want error")
	}
}
