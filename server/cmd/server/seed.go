package main

import (
	"context"
	"errors"
	"log/slog"

	"common/identity"
	"gameplatform/internal/boost"
	"gameplatform/internal/market"
)

// 演示数据的账号，密码都是 demoPassword。只在 DEV_SEED=1 时创建。
const demoPassword = "password123"

var demoUsers = []struct{ key, phone, name string }{
	{"owner", "13800000001", "店主小王"},
	{"booster", "13800000002", "打手阿强"},
	{"buyer", "13800000003", "买家小李"},
	{"newbie", "13800000004", "新人小陈"}, // 还没有任何身份，用来演示打手用邀请码加入
}

// seedDemo 准备一套能直接点的演示数据：两款游戏、一个租户和店铺、一个打手、代练、陪玩和租号商品各一个。
// 已经有游戏时跳过，所以重复启动不会重复创建。
func seedDemo(ctx context.Context, accounts *identity.Module, mk *market.Module, bst *boost.Module) error {
	ms := mk.Service()
	if _, err := ms.GetGameByCode(ctx, "wzry"); err == nil {
		return nil
	} else if !errors.Is(err, market.ErrNotFound) {
		return err
	}
	ids := map[string]uint64{}
	for _, u := range demoUsers {
		id, err := accounts.Service().CreateUser(ctx, identity.NewUser{
			Role: "user", Username: "demo_" + u.key, Password: demoPassword, Phone: u.phone, DisplayName: u.name,
		})
		if err != nil {
			return err
		}
		ids[u.key] = id
	}
	wzry, err := ms.CreateGame(ctx, market.GameInput{Code: "wzry", Name: "王者荣耀", Active: true, Sort: 1, Attrs: market.GameAttrs{
		Servers: []string{"微信区", "QQ区"},
		Ranks:   []string{"青铜", "白银", "黄金", "铂金", "钻石", "星耀", "王者"},
	}})
	if err != nil {
		return err
	}
	if _, err := ms.CreateGame(ctx, market.GameInput{Code: "lolm", Name: "英雄联盟手游", Active: true, Sort: 2, Attrs: market.GameAttrs{
		Servers: []string{"微信区", "QQ区"},
		Ranks:   []string{"黑铁", "青铜", "白银", "黄金", "铂金", "翡翠", "钻石", "大师"},
	}}); err != nil {
		return err
	}
	t, err := ms.CreateTenant(ctx, market.NewTenant{Code: "xingyao", Name: "星耀代练工作室", OwnerUserID: ids["owner"]})
	if err != nil {
		return err
	}
	shop, err := ms.CreateShop(ctx, t.ID, market.ShopInput{Slug: "xingyao", Name: "星耀代练", Intro: "专业王者代练，安全快速"})
	if err != nil {
		return err
	}
	if _, err := ms.SetShopGame(ctx, t.ID, shop.ID, wzry.ID, market.ShopGameInput{BoostEnabled: true, CompanionEnabled: true, RentalEnabled: true, SaleEnabled: true}); err != nil {
		return err
	}
	if _, err := ms.AddBooster(ctx, t.ID, ids["booster"], "阿强"); err != nil {
		return err
	}
	if _, err := bst.Service().CreateItem(ctx, t.ID, boost.ItemInput{
		ShopID: shop.ID, GameID: wzry.ID, Title: "王者荣耀排位代练", Description: "上星耀、冲王者，按段计价",
		StepPrices:   map[string]int64{"青铜": 1000, "白银": 1500, "黄金": 2500, "铂金": 4000, "钻石": 6000, "星耀": 9000},
		HoursPerStep: 12, RequireAccount: true, Active: true,
	}); err != nil {
		return err
	}
	if _, err := bst.Service().CreateItem(ctx, t.ID, boost.ItemInput{
		ShopID: shop.ID, GameID: wzry.ID, Kind: boost.KindCompanion, Title: "王者荣耀陪玩开黑", Description: "技术陪玩，语音开黑，带你上分",
		HourPriceCents: 3000, MinHours: 1, MaxHours: 6, Active: true,
	}); err != nil {
		return err
	}
	if _, err := bst.Service().CreateItem(ctx, t.ID, boost.ItemInput{
		ShopID: shop.ID, GameID: wzry.ID, Kind: boost.KindRental, Title: "王者荣耀星耀号出租", Description: "微信区星耀二，全英雄，50 个皮肤",
		HourPriceCents: 500, MinHours: 1, MaxHours: 72, DepositCents: 5000, Active: true,
		Account: &boost.Credential{Account: "wx_demo_rental", Password: "rent-pass-123", Note: "请勿修改密码和绑定"},
	}); err != nil {
		return err
	}
	if _, err := bst.Service().CreateItem(ctx, t.ID, boost.ItemInput{
		ShopID: shop.ID, GameID: wzry.ID, Kind: boost.KindSale, Title: "王者荣耀王者 50 星账号", Description: "QQ 区，全英雄，120 个皮肤，可换绑手机和实名",
		PriceCents: 128800, Active: true,
		Account: &boost.Credential{Account: "qq_demo_sale", Password: "sale-pass-123", Note: "登录后到安全中心换绑手机，再改密码"},
	}); err != nil {
		return err
	}
	slog.Info("seed: demo data created", "password", demoPassword,
		"owner", demoUsers[0].phone, "booster", demoUsers[1].phone, "buyer", demoUsers[2].phone, "shop", "/market/shops/xingyao")
	return nil
}
