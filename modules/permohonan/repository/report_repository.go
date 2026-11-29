package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/pln-colabora/colabora-be/database/entities"
	"github.com/pln-colabora/colabora-be/pkg/rbac"
	"gorm.io/gorm"
)

// ReportRepository is kept apart from PermohonanRepository so existing fakes of
// that interface do not need report methods.
type ReportRepository interface {
	ReportSource(ctx context.Context, tx *gorm.DB, role, unit, userID, ulp string, logsFrom time.Time) (ReportSource, error)
}

type ReportVendor struct {
	PermohonanID uuid.UUID
	VendorRole   string
	Unit         string
}

type ReportCompletion struct {
	Actor     uuid.UUID
	Role      string
	CreatedAt time.Time
}

type ReportSource struct {
	Units       []string
	Permohonan  []entities.Permohonan
	Vendors     []ReportVendor
	Completions []ReportCompletion
	Drafts      int64
	OldestDraft *time.Time
}

// ReportSource loads every non-draft request in the caller's read scope.
// shortcut: no date window on the request load; add one when a UP3 holds tens of thousands of requests.
func (r *permohonanRepository) ReportSource(ctx context.Context, tx *gorm.DB, role, unit, userID, ulp string, logsFrom time.Time) (ReportSource, error) {
	if tx == nil {
		tx = r.db
	}
	scoped := func() *gorm.DB {
		q := rbac.ApplyReadScope(tx.WithContext(ctx).Model(&entities.Permohonan{}), role, unit, userID)
		if ulp != "" {
			q = q.Where("permohonan.ulp_unit = ?", ulp)
		}
		return q
	}
	var src ReportSource
	if err := rbac.ApplyReadScope(tx.WithContext(ctx).Model(&entities.Permohonan{}), role, unit, userID).
		Where("permohonan.status <> ?", "draft").Distinct().Order("ulp_unit").Pluck("ulp_unit", &src.Units).Error; err != nil {
		return src, err
	}
	if err := scoped().Where("permohonan.status <> ?", "draft").Preload("WorkflowNodes").Find(&src.Permohonan).Error; err != nil {
		return src, err
	}
	if len(src.Permohonan) > 0 {
		ids := make([]uuid.UUID, len(src.Permohonan))
		for i, p := range src.Permohonan {
			ids[i] = p.ID
		}
		if err := tx.WithContext(ctx).Table("vendor_assignments AS va").
			Select("va.permohonan_id, va.vendor_role, u.unit").
			Joins("JOIN users u ON u.id = va.vendor_id").
			Where("va.permohonan_id IN ?", ids).Scan(&src.Vendors).Error; err != nil {
			return src, err
		}
	}
	if err := tx.WithContext(ctx).Table("activity_logs AS l").
		Select("l.actor, u.role, l.created_at").
		Joins("JOIN users u ON u.id = l.actor").
		Where("l.action = ? AND l.created_at >= ?", "node_completed", logsFrom).
		Where("l.permohonan_id IN (?)", scoped().Select("permohonan.id")).
		Scan(&src.Completions).Error; err != nil {
		return src, err
	}
	var drafts []time.Time
	if err := scoped().Where("permohonan.status = ?", "draft").Pluck("permohonan.created_at", &drafts).Error; err != nil {
		return src, err
	}
	src.Drafts = int64(len(drafts))
	for i := range drafts {
		if src.OldestDraft == nil || drafts[i].Before(*src.OldestDraft) {
			src.OldestDraft = &drafts[i]
		}
	}
	return src, nil
}
