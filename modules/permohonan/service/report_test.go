package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pln-colabora/colabora-be/database/entities"
	"github.com/pln-colabora/colabora-be/modules/permohonan/dto"
	"github.com/pln-colabora/colabora-be/modules/permohonan/repository"
	"github.com/pln-colabora/colabora-be/pkg/businessday"
	"github.com/pln-colabora/colabora-be/pkg/rbac"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDailyReportRefusesVendors(t *testing.T) {
	users := &phase3UserRepository{}
	s := &permohonanService{userRepository: users}
	for _, role := range []string{rbac.RoleVendorTiang, rbac.RoleVendorKonstruksi, rbac.RoleVendorSrApp} {
		users.user = entities.User{ID: uuid.New(), Role: role}
		_, err := s.DailyReport(context.Background(), users.user.ID.String(), "")
		assert.ErrorIs(t, err, dto.ErrReportForbidden, role)
	}
}

func TestBuildDailyReport(t *testing.T) {
	wib := businessday.WIB
	at := func(day, hour int) *time.Time {
		v := time.Date(2026, 11, day, hour, 0, 0, 0, wib)
		return &v
	}
	date := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC) }
	node := func(code string, stage int16, done *time.Time) entities.PermohonanActivity {
		status := "available"
		if done != nil {
			status = "completed"
		}
		return entities.PermohonanActivity{WorkflowNode: code, StageNumber: stage, Status: status, CompletedAt: done, SlaBasis: businessday.PaymentBasis}
	}
	no, yes := false, true
	delegated, returned := "delegated", "returned"
	paidOverdue, paidFinished := date(11, 2), date(11, 3)
	nominal, daya := int64(1_500_000), int64(5500)

	survei := node("survei", 2, nil)
	deadline := date(11, 4)
	survei.SlaDeadline = &deadline
	overdue := entities.Permohonan{
		ID: uuid.New(), NoPermohonan: "PBPD-2026-0001", PelangganNama: "CV Maju", UlpUnit: "ULP Menganti",
		JenisSambungan: "JTM/Gardu", JenisPermohonan: "Pasang Baru (PB)", RequestDate: date(10, 30),
		TanggalPembayaran: &paidOverdue, NominalPembayaran: &nominal,
		WorkflowNodes: []entities.PermohonanActivity{node("permohonan", 1, at(2, 9)), survei},
	}

	planned, built, closed := at(5, 10), at(10, 10), at(12, 10)
	finished := entities.Permohonan{
		ID: uuid.New(), NoPermohonan: "PBPD-2026-0002", UlpUnit: "ULP Taman", JenisSambungan: "JTR",
		JenisPermohonan: "Pasang Baru (PB)", RequestDate: date(11, 3), TanggalPembayaran: &paidFinished,
		NominalPembayaran: &nominal, DayaBaru: &daya, KebutuhanTiang: &no, PerluPdkb: &no, NpsDelegationStatus: &delegated,
		WorkflowNodes: []entities.PermohonanActivity{
			node("permohonan", 1, at(3, 9)), node("survei", 2, planned), node("rab_kko_kkf", 3, planned),
			node("kebutuhan_tiang", 3, planned), node("verifikasi_prioritas", 3, planned),
			node("permohonan_perluasan", 3, planned), node("nps_delegation", 3, planned),
			node("wo_konstruksi", 4, built), node("reservasi_material", 4, built), node("tera_app", 4, built),
			node("pelaksanaan_konstruksi", 5, built), node("energize_jaringan", 6, closed),
			node("pemasangan_sr_app", 6, closed), node("entri_mutasi_pdl", 7, closed),
			node("arsip_ail", 7, closed), node("selesai", 7, closed),
		},
	}

	back := at(9, 11)
	returnedRequest := entities.Permohonan{
		ID: uuid.New(), NoPermohonan: "PBPD-2026-0003", UlpUnit: "ULP Taman", JenisSambungan: "JTR",
		RequestDate: date(11, 4), KebutuhanTiang: &yes, NpsDelegationStatus: &returned,
		WorkflowNodes: []entities.PermohonanActivity{
			node("permohonan", 1, at(4, 9)), node("survei", 2, back), node("rab_kko_kkf", 3, back),
			node("kebutuhan_tiang", 3, back), node("verifikasi_prioritas", 3, back),
			node("permohonan_perluasan", 3, back), node("nps_delegation", 3, back),
		},
	}

	teknik, vendor := uuid.New(), uuid.New()
	oldestDraft := time.Date(2026, 11, 17, 8, 0, 0, 0, wib)
	src := repository.ReportSource{
		Units:      []string{"ULP Menganti", "ULP Taman"},
		Permohonan: []entities.Permohonan{overdue, finished, returnedRequest},
		Completions: []repository.ReportCompletion{
			{Actor: teknik, Role: "teknik", CreatedAt: *at(25, 9)},
			{Actor: vendor, Role: "vendor-konstruksi", CreatedAt: *at(25, 14)},
			{Actor: teknik, Role: "teknik", CreatedAt: *at(24, 9)},
			{Actor: teknik, Role: "teknik", CreatedAt: *at(24, 10)},
			{Actor: teknik, Role: "teknik", CreatedAt: *at(23, 9)},
			{Actor: teknik, Role: "teknik", CreatedAt: *at(20, 9)},
			{Actor: teknik, Role: "teknik", CreatedAt: *at(19, 9)},
		},
		Drafts:      2,
		OldestDraft: &oldestDraft,
	}
	target := 10
	report, err := buildDailyReport(src, "", map[string]*int{"JTR": &target}, time.Date(2026, 11, 26, 10, 0, 0, 0, wib))
	require.NoError(t, err)

	assert.Equal(t, "2026-11-01", report.PeriodStart)
	assert.Equal(t, 1, report.Summary.Active)
	assert.Equal(t, 1, report.Summary.ActiveAtStart)
	assert.Equal(t, 1, report.Summary.Overdue)
	require.NotNil(t, report.Summary.OnTimeRate)
	assert.Equal(t, 0.0, *report.Summary.OnTimeRate)
	assert.Equal(t, 1, report.Summary.Completed)
	assert.Equal(t, 1, report.Summary.CompletedPB)
	assert.Equal(t, int64(5500), report.Summary.ConnectedVA)
	assert.Equal(t, int64(3_000_000), report.Summary.PaymentsReceived)
	assert.Equal(t, 1, report.Stages[1].Overdue)

	// 3 Nov payment → planning done 5 Nov (2 days) → build 10 Nov (3) → closed 12 Nov (2).
	assert.Equal(t, 2.0, report.Phases.Total.Perencanaan)
	assert.Equal(t, 3.0, report.Phases.Total.Konstruksi)
	assert.Equal(t, 2.0, report.Phases.Total.Penutupan)
	require.Len(t, report.Phases.ByConnection, 1)
	assert.Equal(t, 7.0, report.Phases.ByConnection[0].AverageDays)
	assert.Equal(t, &target, report.Phases.ByConnection[0].TargetDays)

	require.Len(t, report.Overdue, 1)
	assert.Equal(t, "survei", report.Overdue[0].WorkflowNode)
	assert.Equal(t, "teknik", report.Overdue[0].OwnerRole)
	assert.Equal(t, 16, report.Overdue[0].DaysLate)

	require.Len(t, report.Weeks, 5)
	assert.Equal(t, 2, report.Weeks[1].Received)
	assert.Equal(t, 1, report.Weeks[2].Completed)
	assert.Equal(t, 1, report.Weeks[2].Returned)

	assert.Equal(t, "2026-11-25", report.Roles.Date)
	assert.Equal(t, 2, report.Roles.Users)
	assert.Equal(t, 2, report.Roles.Completed)
	assert.Equal(t, 1.0, report.Roles.Average)
	require.NotEmpty(t, report.Roles.Rows)
	assert.Equal(t, "teknik", report.Roles.Rows[0].Role)
	assert.Equal(t, 1, report.Roles.Rows[0].Completed)
	assert.Equal(t, 1.0, report.Roles.Rows[0].Average)
	assert.Equal(t, 1, report.Roles.Rows[0].Open)
	assert.Equal(t, 1, report.Roles.Rows[0].Overdue)

	assert.Equal(t, "ULP Menganti", report.Attention.OverdueTopUlp)
	assert.Equal(t, "teknik", report.Attention.OverdueTopOwner)
	assert.Equal(t, 2, report.Attention.Drafts)
	require.NotNil(t, report.Attention.OldestDraftDays)
	assert.Equal(t, 7, *report.Attention.OldestDraftDays)

	require.Len(t, report.UlpRows, 2)
	assert.Equal(t, 1, report.UlpRows[0].Overdue)
	assert.Equal(t, 2, report.UlpTotal.Received)
	assert.Equal(t, 1, report.Profile.Ages[2].Count) // 18 working days since 2 Nov
}
