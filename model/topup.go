package model

import (
	"errors"

	"gorm.io/gorm"

	"github.com/songquanpeng/one-api/common/helper"
	"github.com/songquanpeng/one-api/common/random"
)

const (
	TopUpStatusPending = "pending"
	TopUpStatusSuccess = "success"
)

// TopUp 在线充值订单。Amount 为到账额度（quota 单位），Money 为实付金额（单位：分）
type TopUp struct {
	Id           int    `json:"id"`
	UserId       int    `json:"user_id" gorm:"index"`
	Amount       int64  `json:"amount" gorm:"bigint"`
	Money        int64  `json:"money" gorm:"bigint"`
	TradeNo      string `json:"trade_no" gorm:"type:varchar(64);uniqueIndex"`
	PayMethod    string `json:"pay_method" gorm:"type:varchar(32)"`
	CreateTime   int64  `json:"create_time" gorm:"bigint"`
	CompleteTime int64  `json:"complete_time" gorm:"bigint"`
	Status       string `json:"status" gorm:"type:varchar(32);index"`
}

func CreateTopUp(userId int, money int64, amount int64, payMethod string) (*TopUp, error) {
	topUp := &TopUp{
		UserId:     userId,
		Amount:     amount,
		Money:      money,
		TradeNo:    random.GetUUID(),
		PayMethod:  payMethod,
		CreateTime: helper.GetTimestamp(),
		Status:     TopUpStatusPending,
	}
	err := DB.Create(topUp).Error
	if err != nil {
		return nil, err
	}
	return topUp, nil
}

func GetTopUpByTradeNo(tradeNo string) (*TopUp, error) {
	if tradeNo == "" {
		return nil, errors.New("订单号为空")
	}
	topUp := &TopUp{}
	err := DB.Where("trade_no = ?", tradeNo).First(topUp).Error
	return topUp, err
}

// CompleteTopUp 将订单置为成功并给用户加额度，返回是否由本次调用首次完成。
// 通过「仅 pending 可更新为 success」的条件更新抢占状态，重复回调只会有一次到账。
func CompleteTopUp(tradeNo string) (topUp *TopUp, completed bool, err error) {
	topUp = &TopUp{}
	err = DB.Transaction(func(tx *gorm.DB) error {
		err := tx.Where("trade_no = ?", tradeNo).First(topUp).Error
		if err != nil {
			return err
		}
		now := helper.GetTimestamp()
		res := tx.Model(&TopUp{}).
			Where("trade_no = ? AND status = ?", tradeNo, TopUpStatusPending).
			Updates(map[string]interface{}{
				"status":        TopUpStatusSuccess,
				"complete_time": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// 已被处理过，幂等返回
			return nil
		}
		completed = true
		// 同步内存中的订单状态，返回给调用方的是更新后的数据
		topUp.Status = TopUpStatusSuccess
		topUp.CompleteTime = now
		return tx.Model(&User{}).Where("id = ?", topUp.UserId).
			Update("quota", gorm.Expr("quota + ?", topUp.Amount)).Error
	})
	if err != nil {
		return nil, false, err
	}
	return topUp, completed, nil
}
