package admin

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Ardiputra614/arves-go/database"
	"github.com/Ardiputra614/arves-go/middleware"
	"github.com/Ardiputra614/arves-go/web"

	"arvemart-go/app/models"
)

// Aksi audit, sama dengan AuditAction di lib/audit.ts.
const (
	AuditUserCreate      = "user.create"
	AuditUserUpdate      = "user.update"
	AuditUserDelete      = "user.delete"
	AuditProductSync     = "product.sync"
	AuditMarginUpdate    = "margin.update"
	AuditProfilUpdate    = "profil_aplikasi.update"
	AuditTxForceRetry    = "transaction.force_retry"
	AuditSettingsUpdated = "settings.update"
	AuditProductService  = "product.service"
)

// audit mencatat aksi admin ke tabel audit_logs seperti createAuditLog di
// Next. Gagal mencatat tidak menggagalkan aksinya, hanya ditulis ke log.
func (a *Admin) audit(c *web.Context, action, targetType string, targetID any, oldData, newData, meta any) {
	u := me(c)
	row := models.AuditLog{
		Action: action, TargetType: targetType, TargetID: fmt.Sprint(targetID),
		OldData: jsonText(oldData), NewData: jsonText(newData), Metadata: jsonText(meta),
		CreatedAt: time.Now().UTC(),
	}
	if u.ID != 0 {
		id, role := u.ID, u.Role
		row.UserID, row.UserRole = &id, &role
	}
	if ip := middleware.ClientIP(c.Request); ip != "" {
		row.IPAddress = &ip
	}
	if ua := c.Header("User-Agent"); ua != "" {
		if len(ua) > 500 {
			ua = ua[:500]
		}
		row.UserAgent = &ua
	}
	if err := database.For[models.AuditLog](a.App.DB).Create(c.Context(), &row); err != nil {
		a.log().Error("[AUDIT] gagal mencatat audit log", "action", action, "error", err)
	}
}

func jsonText(v any) *string {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	s := string(raw)
	return &s
}
