package dto

import "errors"

// ErrReportForbidden keeps the daily report to PLN staff; vendor accounts are refused.
var ErrReportForbidden = errors.New("laporan harian hanya untuk karyawan PLN")

// DailyReportResponse feeds the executive "Laporan harian" page. Counts follow
// the caller's read scope; power is VA, money is whole rupiah, durations are
// working days.
type DailyReportResponse struct {
	GeneratedAt string          `json:"generated_at"`
	PeriodStart string          `json:"period_start"`
	PeriodEnd   string          `json:"period_end"`
	Ulp         string          `json:"ulp"`
	Units       []string        `json:"units"`
	Summary     ReportSummary   `json:"summary"`
	Attention   ReportAttention `json:"attention"`
	Stages      []ReportStage   `json:"stages"`
	Phases      ReportPhases    `json:"phases"`
	Overdue     []ReportOverdue `json:"overdue"`
	UlpRows     []ReportUlpRow  `json:"ulp_rows"`
	UlpTotal    ReportUlpRow    `json:"ulp_total"`
	Weeks       []ReportWeek    `json:"weeks"`
	Roles       ReportRoles     `json:"roles"`
	Profile     ReportProfile   `json:"profile"`
}

type ReportSummary struct {
	Active           int      `json:"active"`
	ActiveAtStart    int      `json:"active_at_start"`
	ActivePowerVA    int64    `json:"active_power_va"`
	Completed        int      `json:"completed"`
	CompletedPB      int      `json:"completed_pb"`
	CompletedPD      int      `json:"completed_pd"`
	ConnectedVA      int64    `json:"connected_va"`
	ConnectedVAPrev  int64    `json:"connected_va_previous"`
	PaymentsReceived int64    `json:"payments_received"`
	Overdue          int      `json:"overdue"`
	OnTimeRate       *float64 `json:"on_time_rate"`
}

type ReportAttention struct {
	OverdueTopUlp        string `json:"overdue_top_ulp"`
	OverdueTopUlpCount   int    `json:"overdue_top_ulp_count"`
	OverdueTopOwner      string `json:"overdue_top_owner"`
	OverdueTopOwnerCount int    `json:"overdue_top_owner_count"`
	OverdueTopVendor     string `json:"overdue_top_vendor"`
	Drafts               int    `json:"drafts"`
	OldestDraftDays      *int   `json:"oldest_draft_days"`
	TemporaryEnergize    int    `json:"temporary_energize"`
}

type ReportStage struct {
	Stage   int16 `json:"stage"`
	Total   int   `json:"total"`
	OnTime  int   `json:"on_time"`
	DueSoon int   `json:"due_soon"`
	Overdue int   `json:"overdue"`
}

type ReportPhaseRow struct {
	Ulp         string  `json:"ulp"`
	Count       int     `json:"count"`
	Perencanaan float64 `json:"perencanaan"`
	Konstruksi  float64 `json:"konstruksi"`
	Penutupan   float64 `json:"penutupan"`
	Total       float64 `json:"total"`
}

type ReportConnectionDuration struct {
	JenisSambungan string  `json:"jenis_sambungan"`
	Count          int     `json:"count"`
	AverageDays    float64 `json:"average_days"`
	TargetDays     *int    `json:"target_days"`
}

type ReportPhases struct {
	Rows         []ReportPhaseRow           `json:"rows"`
	Total        ReportPhaseRow             `json:"total"`
	ByConnection []ReportConnectionDuration `json:"by_connection"`
}

type ReportOverdue struct {
	ID             string `json:"id"`
	NoPermohonan   string `json:"no_permohonan"`
	PelangganNama  string `json:"pelanggan_nama"`
	UlpUnit        string `json:"ulp_unit"`
	JenisSambungan string `json:"jenis_sambungan"`
	PowerVA        int64  `json:"power_va"`
	WorkflowNode   string `json:"workflow_node"`
	Stage          int16  `json:"stage"`
	OwnerRole      string `json:"owner_role"`
	DaysLate       int    `json:"days_late"`
}

type ReportUlpRow struct {
	Ulp         string   `json:"ulp"`
	Active      int      `json:"active"`
	Received    int      `json:"received"`
	Completed   int      `json:"completed"`
	ConnectedVA int64    `json:"connected_va"`
	Payments    int64    `json:"payments"`
	Overdue     int      `json:"overdue"`
	OnTimeRate  *float64 `json:"on_time_rate"`
}

type ReportWeek struct {
	Start     string `json:"start"`
	End       string `json:"end"`
	Received  int    `json:"received"`
	Completed int    `json:"completed"`
	Returned  int    `json:"returned"`
}

type ReportRoles struct {
	Date      string          `json:"date"`
	Users     int             `json:"users"`
	Completed int             `json:"completed"`
	Average   float64         `json:"average"`
	Rows      []ReportRoleRow `json:"rows"`
}

type ReportRoleRow struct {
	Role      string  `json:"role"`
	Completed int     `json:"completed"`
	Average   float64 `json:"average"`
	Open      int     `json:"open"`
	Overdue   int     `json:"overdue"`
}

type ReportBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type ReportProfile struct {
	Ages          []ReportBucket `json:"ages"`
	Connections   []ReportBucket `json:"connections"`
	HighPriority  int            `json:"high_priority"`
	PolesRequired int            `json:"poles_required"`
	PDKBRequired  int            `json:"pdkb_required"`
	Payments      int64          `json:"payments"`
}
