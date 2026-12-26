package boost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"gameplatform/internal/market"

	"github.com/gin-gonic/gin"
)

// BoosterMaxActiveLimit 是商家能设的最大接单上限。
const BoosterMaxActiveLimit = 50

// BoosterSettings 是商家的打手接单规则。
type BoosterSettings struct {
	// MaxActive：每个打手同时最多做几单（代练中、陪玩中），0 表示不限。
	// 只限制打手自己在工作台接单，店铺派单不受限。
	MaxActive int `json:"max_active"`
}

func (s *Service) boosterSettings(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenantID uint64) (BoosterSettings, error) {
	var st BoosterSettings
	err := q.QueryRowContext(ctx, `SELECT booster_max_active FROM boost_tenant_settings WHERE tenant_id = ?`, tenantID).Scan(&st.MaxActive)
	if errors.Is(err, sql.ErrNoRows) {
		return BoosterSettings{}, nil
	}
	return st, err
}

// BoosterSettings 取商家的打手接单规则，没设置过的是不限。
func (s *Service) BoosterSettings(ctx context.Context, tenantID uint64) (BoosterSettings, error) {
	return s.boosterSettings(ctx, s.db, tenantID)
}

// SetBoosterSettings 修改打手接单规则。
func (s *Service) SetBoosterSettings(ctx context.Context, tenantID uint64, st BoosterSettings) (BoosterSettings, error) {
	if st.MaxActive < 0 || st.MaxActive > BoosterMaxActiveLimit {
		return BoosterSettings{}, invalid(fmt.Sprintf("接单上限是 0 到 %d 单，0 表示不限", BoosterMaxActiveLimit))
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO boost_tenant_settings (tenant_id, booster_max_active, updated_at) VALUES (?, ?, ?)
 ON DUPLICATE KEY UPDATE booster_max_active = VALUES(booster_max_active), updated_at = VALUES(updated_at)`, tenantID, st.MaxActive, s.m.now())
	if err != nil {
		return BoosterSettings{}, err
	}
	return st, nil
}

// checkBoosterLimit 在接单的事务里检查打手手上的单有没有到商家定的上限。
func (s *Service) checkBoosterLimit(ctx context.Context, tx *sql.Tx, tenantID, boosterID uint64) error {
	st, err := s.boosterSettings(ctx, tx, tenantID)
	if err != nil || st.MaxActive == 0 {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM boost_orders WHERE booster_id = ? AND tenant_id = ? AND status = 'in_progress'`,
		boosterID, tenantID).Scan(&n); err != nil {
		return err
	}
	if n >= st.MaxActive {
		return invalid(fmt.Sprintf("店铺规定每人同时最多做 %d 单，你手上已经有 %d 单了，先完成再来接", st.MaxActive, n))
	}
	return nil
}

func (m *Module) handleBoosterSettings(c *gin.Context) {
	st, err := m.Service().BoosterSettings(c.Request.Context(), market.TenantFrom(c))
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

func (m *Module) handleSetBoosterSettings(c *gin.Context) {
	var req BoosterSettings
	if !bind(c, &req) {
		return
	}
	st, err := m.Service().SetBoosterSettings(c.Request.Context(), market.TenantFrom(c), req)
	if err != nil {
		writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}
