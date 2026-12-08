package app

import (
	"context"
	"fmt"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

func (a *App) Bootstrap(ctx context.Context) error {
	var n int
	if err := a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if a.Cfg.BootstrapAdminPass == "" {
		return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD required for first start")
	}
	hash, err := crypto.HashPassword(a.Cfg.BootstrapAdminPass)
	if err != nil {
		return err
	}
	id := uuid.New()
	_, err = a.DB.Exec(ctx, `
		INSERT INTO admin_users(id, email, password_hash, display_name, must_reset_password)
		VALUES($1,$2,$3,'Bootstrap Admin', true)`, id, a.Cfg.BootstrapAdminEmail, hash)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec(ctx, `
		INSERT INTO admin_role_bindings(admin_id, role_id)
		SELECT $1, id FROM roles WHERE name='Super Admin'`, id)
	if err != nil {
		return err
	}
	a.Log.Info("bootstrap admin created", "email", a.Cfg.BootstrapAdminEmail)

	for i := 0; i < 8; i++ {
		code, err := crypto.RandomToken(12)
		if err != nil {
			return err
		}
		_, err = a.DB.Exec(ctx, `
			INSERT INTO admin_recovery_codes(admin_id, code_hash) VALUES($1,$2)`,
			id, crypto.SHA256Hex(code))
		if err != nil {
			return err
		}
		a.Log.Warn("RECOVERY_CODE (store securely, shown once)", "index", i+1, "code", code)
	}
	_, _ = a.DB.Exec(ctx, `
		INSERT INTO audit_events(actor, action, object, result)
		VALUES('system','admin.bootstrap',$1,'ok')`, a.Cfg.BootstrapAdminEmail)
	return nil
}
