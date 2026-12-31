package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"vitoolbox/internal/audit"
	"vitoolbox/internal/db"
)

type dbConfigRequest struct {
	Driver     string `json:"driver"`
	DSN        string `json:"dsn"`
	SQLitePath string `json:"sqlite_path"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Database   string `json:"database"`
	HotSwitch  *bool  `json:"hot_switch"`
}

func (req dbConfigRequest) config() db.Config {
	return db.Config{
		Driver:     req.Driver,
		DSN:        req.DSN,
		SQLitePath: req.SQLitePath,
		Host:       req.Host,
		Port:       req.Port,
		User:       req.User,
		Password:   req.Password,
		Database:   req.Database,
	}
}

func (s *Server) resolveIncomingDBConfig(req dbConfigRequest) db.Config {
	current := s.store.Database().Config()
	incoming := req.config().Normalize()
	prev := current
	if incoming.Driver == db.DriverMySQL {
		if saved, ok, err := db.LoadBootstrapConfig(s.cfg.DataDir); err == nil && ok && saved.Driver == db.DriverMySQL {
			if prev.Driver != db.DriverMySQL || prev.Password == "" {
				prev = saved
			}
		}
	}
	merged := incoming.MergeSecret(prev).Normalize()
	if merged.Driver == db.DriverSQLite && merged.SQLitePath == "" && merged.DSN == "" {
		merged.SQLitePath = db.DefaultSQLitePath(s.cfg.DataDir)
		merged.DSN = merged.SQLitePath
	}
	return merged
}

func dbConfigDetail(c db.Config) string {
	c = c.Normalize()
	if c.Driver == db.DriverSQLite {
		return fmt.Sprintf("driver=sqlite, sqlite_path=%s", c.SQLitePath)
	}
	return fmt.Sprintf("driver=mysql, host=%s, port=%d, database=%s, user=%s", c.Host, c.Port, c.Database, c.User)
}

func dbConfigTarget(c db.Config) string {
	c = c.Normalize()
	if c.Driver == db.DriverMySQL && c.Database != "" {
		return "mysql/" + c.Database
	}
	return c.Driver
}

// GET /api/admin/db
func (s *Server) handleAdminGetDB(w http.ResponseWriter, r *http.Request) {
	mgr := s.store.Database()
	if mgr == nil {
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, "数据库管理器未初始化", "", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status := mgr.Status(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"driver":           mgr.Config().Driver,
		"healthy":          status.Healthy,
		"latency_ms":       status.LatencyMs,
		"tables":           status.Tables,
		"current":          mgr.Config().Masked(),
		"status":           status,
		"bootstrap_path":   mgr.BootstrapPath(),
		"env_override":     s.cfg.DBFromEnv,
		"restart_required": false,
	})
}

// POST /api/admin/db/test
func (s *Server) handleAdminTestDB(w http.ResponseWriter, r *http.Request) {
	var req dbConfigRequest
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBTest, audit.ActorAdmin, "db", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	merged := s.resolveIncomingDBConfig(req)
	target := dbConfigTarget(merged)
	if err := merged.Validate(); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBTest, audit.ActorAdmin, target, "reason=validation_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	status, err := db.TestConnection(ctx, merged, s.cfg.DataDir)
	if err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBTest, audit.ActorAdmin, target, dbConfigDetail(merged), err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeDBError, err.Error(), "", nil)
		return
	}
	s.logAudit(r, audit.CategoryAdmin, audit.ActionDBTest, audit.ActorAdmin, target, audit.StatusSuccess,
		fmt.Sprintf("%s, latency_ms=%.2f, version=%s", dbConfigDetail(merged), status.LatencyMs, status.Version))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"driver":     merged.Driver,
		"latency_ms": status.LatencyMs,
		"version":    status.Version,
		"message":    "数据库连接测试通过",
	})
}

// PUT /api/admin/db
func (s *Server) handleAdminUpdateDB(w http.ResponseWriter, r *http.Request) {
	var req dbConfigRequest
	if err := decodeAdminJSON(r, &req); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, "db", "reason=bad_request", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeInvalidJSON, err.Error(), "", nil)
		return
	}
	merged := s.resolveIncomingDBConfig(req)
	target := dbConfigTarget(merged)
	if err := merged.Validate(); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, target, "reason=validation_failed", err)
		writeAPIError(w, http.StatusBadRequest, ErrCodeValidationFailed, err.Error(), "", nil)
		return
	}

	hotSwitch := true
	if req.HotSwitch != nil {
		hotSwitch = *req.HotSwitch
	}
	if err := s.store.Database().SaveBootstrap(merged); err != nil {
		s.logAuditError(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, target, "reason=save_bootstrap", err)
		writeAPIError(w, http.StatusInternalServerError, ErrCodeDBError, err.Error(), "", nil)
		return
	}

	updateDetail := fmt.Sprintf("%s, hot_switch=%t", dbConfigDetail(merged), hotSwitch)
	if !hotSwitch {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, target, audit.StatusSuccess, updateDetail+", restart_required=true")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"hot_switched":     false,
			"restart_required": true,
			"current":          merged.Masked(),
			"env_override":     s.cfg.DBFromEnv,
			"message":          "数据库配置已保存，请重启服务后生效",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.store.SwitchDatabase(ctx, merged, s.store.Admin()); err != nil {
		s.logAudit(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, target, audit.StatusSuccess,
			updateDetail+", hot_switched=false, restart_required=true, warning="+err.Error())
		s.logAudit(r, audit.CategoryAdmin, audit.ActionDBSwitch, audit.ActorAdmin, target, audit.StatusFailed, "error="+err.Error())
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"hot_switched":     false,
			"restart_required": true,
			"warning":          err.Error(),
			"current":          merged.Masked(),
			"env_override":     s.cfg.DBFromEnv,
			"message":          "数据库配置已保存，但运行时切换失败（" + err.Error() + "），请重启服务后生效",
		})
		return
	}

	status := s.store.Database().Status(ctx)
	s.logAudit(r, audit.CategoryAdmin, audit.ActionDBUpdate, audit.ActorAdmin, target, audit.StatusSuccess, updateDetail+", hot_switched=true")
	s.logAudit(r, audit.CategoryAdmin, audit.ActionDBSwitch, audit.ActorAdmin, target, audit.StatusSuccess, dbConfigDetail(merged))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"hot_switched":     true,
		"restart_required": false,
		"current":          s.store.Database().Config().Masked(),
		"status":           status,
		"env_override":     s.cfg.DBFromEnv,
		"message":          "数据库配置已保存并完成运行时热切换",
	})
}
