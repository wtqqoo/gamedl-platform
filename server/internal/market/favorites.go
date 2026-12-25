package market

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"common/identity"
)

// 收藏店铺：买家在店铺页点收藏，在“我的收藏”里找回常去的店。店铺页显示收藏人数。
// 只能收藏买家看得到的店铺；店铺打烊或商家被暂停后，收藏还在，但“我的收藏”里不再显示，恢复营业后自动回来。

// MaxFavorites 是每人最多收藏的店铺数。
const MaxFavorites = 200

// FavoriteState 是某个用户对某家店的收藏状态。
type FavoriteState struct {
	Favorited bool `json:"favorited"`
	Count     int  `json:"favorite_count"`
}

// FavoriteCount 是店铺的收藏人数。
func (s *Service) FavoriteCount(ctx context.Context, shopID uint64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_favorites WHERE shop_id = ?`, shopID).Scan(&n)
	return n, err
}

// Favorite 收藏或取消收藏买家可见的店铺，重复操作没有副作用。
func (s *Service) Favorite(ctx context.Context, userID uint64, slug string, on bool) (FavoriteState, error) {
	sh, err := s.PublicShop(ctx, slug)
	if err != nil {
		return FavoriteState{}, err
	}
	if on {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_favorites WHERE user_id = ?`, userID).Scan(&n); err != nil {
			return FavoriteState{}, err
		}
		if n >= MaxFavorites {
			return FavoriteState{}, invalid("最多收藏 200 家店铺，先取消一些吧")
		}
		_, err = s.db.ExecContext(ctx, `INSERT IGNORE INTO shop_favorites (user_id, shop_id, created_at) VALUES (?, ?, ?)`, userID, sh.ID, s.m.now())
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM shop_favorites WHERE user_id = ? AND shop_id = ?`, userID, sh.ID)
	}
	if err != nil {
		return FavoriteState{}, err
	}
	return s.favoriteState(ctx, userID, sh.ID)
}

func (s *Service) favoriteState(ctx context.Context, userID, shopID uint64) (FavoriteState, error) {
	var st FavoriteState
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM shop_favorites WHERE user_id = ? AND shop_id = ?),
  (SELECT COUNT(*) FROM shop_favorites WHERE shop_id = ?)`, userID, shopID, shopID).Scan(&st.Favorited, &st.Count)
	return st, err
}

// Favorites 列出用户收藏的、现在可见的店铺，最近收藏的在前。
func (s *Service) Favorites(ctx context.Context, userID uint64) ([]Shop, error) {
	return s.listShops(ctx, `SELECT `+shopCols+` FROM shops s JOIN shop_favorites f ON f.shop_id = s.id
		WHERE f.user_id = ? AND `+visibleShop+` ORDER BY f.created_at DESC, s.id`, userID)
}

// GET /me/favorite-shops → {items: [Shop]}
func (m *Module) handleFavorites(c *gin.Context) {
	items, err := m.Service().Favorites(c.Request.Context(), identity.PrincipalFrom(c).UserID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /me/favorite-shops/:slug → FavoriteState
func (m *Module) handleFavoriteState(c *gin.Context) {
	svc := m.Service()
	sh, err := svc.PublicShop(c.Request.Context(), c.Param("slug"))
	if err != nil {
		writeErr(c, err)
		return
	}
	st, err := svc.favoriteState(c.Request.Context(), identity.PrincipalFrom(c).UserID, sh.ID)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

// PUT / DELETE /me/favorite-shops/:slug → FavoriteState
func (m *Module) handleSetFavorite(on bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		st, err := m.Service().Favorite(c.Request.Context(), identity.PrincipalFrom(c).UserID, c.Param("slug"), on)
		if err != nil {
			writeErr(c, err)
			return
		}
		c.JSON(http.StatusOK, st)
	}
}
