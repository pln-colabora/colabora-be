package service

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pln-colabora/colabora-be/database/entities"
	"github.com/pln-colabora/colabora-be/modules/permohonan/dto"
	"github.com/pln-colabora/colabora-be/modules/permohonan/repository"
	"github.com/pln-colabora/colabora-be/pkg/businessday"
	"github.com/pln-colabora/colabora-be/pkg/rbac"
	"github.com/pln-colabora/colabora-be/pkg/workflow"
)

type DailyReportService interface {
	DailyReport(ctx context.Context, userID, ulp string) (dto.DailyReportResponse, error)
}

// reportAverageDays is the window behind the "kemarin vs rata-rata" lead measure.
const reportAverageDays = 5

func (s *permohonanService) DailyReport(ctx context.Context, userID, ulp string) (dto.DailyReportResponse, error) {
	requester, err := s.userRepository.GetUserById(ctx, s.db, userID)
	if err != nil {
		return dto.DailyReportResponse{}, err
	}
	if rbac.IsVendor(requester.Role) {
		return dto.DailyReportResponse{}, dto.ErrReportForbidden
	}
	reports, ok :=s.permohonanRepository.(repository.ReportRepository)
	if !ok {
		return dto.DailyReportResponse{}, errors.New("report repository unavailable")
	}
	ulp = strings.TrimSpace(ulp)
	now := time.Now().In(businessday.WIB)
	workdays := previousWorkdays(now, reportAverageDays+1)
	src, err := reports.ReportSource(ctx, s.db, requester.Role, requester.Unit, requester.ID.String(), ulp, workdays[len(workdays)-1])
	if err != nil {
		return dto.DailyReportResponse{}, err
	}
	targets := map[string]*int{}
	for _, jenis := range rbac.AllJenisSambungan {
		if rule, err := s.slaRuleRepository.GetByActivityAndJenis(ctx, s.db, 17, jenis); err == nil {
			days := int(rule.OffsetDays)
			targets[jenis] = &days
		}
	}
	return buildDailyReport(src, ulp, targets, now)
}

// previousWorkdays returns the n working days before today, most recent first.
func previousWorkdays(now time.Time, n int) []time.Time {
	days := make([]time.Time, 0, n)
	for d := businessday.Date(now); len(days) < n; {
		d = d.AddDate(0, 0, -1)
		working, err := businessday.IsWorking(d)
		if err != nil {
			working = d.Weekday() != time.Saturday && d.Weekday() != time.Sunday
		}
		if working {
			days = append(days, d)
		}
	}
	return days
}

func round1(value float64) float64 { return math.Round(value*10) / 10 }

func onTimeRate(active, overdue int) *float64 {
	if active == 0 {
		return nil
	}
	rate := round1(float64(active-overdue) / float64(active) * 100)
	return &rate
}

// powerVA is the power a request adds: new power minus existing power.
func powerVA(p entities.Permohonan) int64 {
	if p.DayaBaru == nil {
		return 0
	}
	added := *p.DayaBaru
	if p.DayaLama != nil {
		added -= *p.DayaLama
	}
	return max(added, 0)
}

func nodeCompletedAt(p entities.Permohonan, code workflow.Code) *time.Time {
	for _, n := range p.WorkflowNodes {
		if n.WorkflowNode == string(code) && n.CompletedAt != nil {
			return n.CompletedAt
		}
	}
	return nil
}

// phaseDurations splits payment-to-finish into planning (stage 1-3),
// construction (4-5) and closing (6-7) working days, each ending at the last
// completion inside its stages.
func phaseDurations(p entities.Permohonan, finished time.Time) ([3]int, bool) {
	start := p.RequestDate
	if p.TanggalPembayaran != nil {
		start = *p.TanggalPembayaran
	}
	var planned, built time.Time
	for _, n := range p.WorkflowNodes {
		if n.CompletedAt == nil {
			continue
		}
		if n.StageNumber <= 3 && n.CompletedAt.After(planned) {
			planned = *n.CompletedAt
		} else if n.StageNumber >= 4 && n.StageNumber <= 5 && n.CompletedAt.After(built) {
			built = *n.CompletedAt
		}
	}
	if planned.IsZero() || built.IsZero() {
		return [3]int{}, false
	}
	var out [3]int
	for i, span := range [3][2]time.Time{{start, planned}, {planned, built}, {built, finished}} {
		days, err := businessday.Remaining(span[1], span[0])
		if err != nil {
			return [3]int{}, false
		}
		out[i] = max(days, 0)
	}
	return out, true
}

type phaseSum struct {
	count int
	days  [3]int
}

func (a phaseSum) row(ulp string) dto.ReportPhaseRow {
	row := dto.ReportPhaseRow{Ulp: ulp, Count: a.count}
	if a.count == 0 {
		return row
	}
	n := float64(a.count)
	row.Perencanaan = round1(float64(a.days[0]) / n)
	row.Konstruksi = round1(float64(a.days[1]) / n)
	row.Penutupan = round1(float64(a.days[2]) / n)
	row.Total = round1(float64(a.days[0]+a.days[1]+a.days[2]) / n)
	return row
}

func buildDailyReport(src repository.ReportSource, ulp string, targets map[string]*int, now time.Time) (dto.DailyReportResponse, error) {
	const day = "2006-01-02"
	today := businessday.Date(now)
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, businessday.WIB)
	tomorrow := today.AddDate(0, 0, 1)
	prevStart := start.AddDate(0, -1, 0)
	prevEnd := prevStart.AddDate(0, 0, today.Day())
	inPeriod := func(t time.Time) bool {
		d := businessday.Date(t)
		return !d.Before(start) && d.Before(tomorrow)
	}

	report := dto.DailyReportResponse{
		GeneratedAt: now.Format(time.RFC3339),
		PeriodStart: start.Format(day),
		PeriodEnd:   today.Format(day),
		Ulp:         ulp,
		Units:       src.Units,
		Stages:      make([]dto.ReportStage, 7),
		Overdue:     []dto.ReportOverdue{},
	}
	for i := range report.Stages {
		report.Stages[i].Stage = int16(i + 1)
	}

	units := src.Units
	if ulp != "" {
		units = []string{ulp}
	}
	ulpRows := map[string]*dto.ReportUlpRow{}
	for _, u := range units {
		ulpRows[u] = &dto.ReportUlpRow{Ulp: u}
	}
	rowFor := func(u string) *dto.ReportUlpRow {
		if ulpRows[u] == nil {
			ulpRows[u] = &dto.ReportUlpRow{Ulp: u}
			units = append(units, u)
		}
		return ulpRows[u]
	}

	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		if d.Equal(start) || d.Weekday() == time.Monday {
			report.Weeks = append(report.Weeks, dto.ReportWeek{Start: d.Format(day)})
		}
		report.Weeks[len(report.Weeks)-1].End = d.Format(day)
	}
	weekOf := func(t time.Time) *dto.ReportWeek {
		date := businessday.Date(t).Format(day)
		for i := range report.Weeks {
			if date >= report.Weeks[i].Start && date <= report.Weeks[i].End {
				return &report.Weeks[i]
			}
		}
		return nil
	}

	roleRows := map[string]*dto.ReportRoleRow{}
	roleFor := func(role string) *dto.ReportRoleRow {
		if roleRows[role] == nil {
			roleRows[role] = &dto.ReportRoleRow{Role: role}
		}
		return roleRows[role]
	}
	vendorUnits := map[string]string{}
	for _, v := range src.Vendors {
		vendorUnits[v.PermohonanID.String()+v.VendorRole] = v.Unit
	}
	overdueVendors := map[string]map[string]int{}
	overdueByUlp := map[string]int{}
	phases := map[string]*phaseSum{}
	var phaseTotal phaseSum
	connections := map[string]*phaseSum{}
	ages := []dto.ReportBucket{{Label: "0–5"}, {Label: "6–10"}, {Label: "11–20"}, {Label: "21–50"}, {Label: "> 50"}}
	activeByConnection := map[string]int{}

	for _, p := range src.Permohonan {
		evaluated, err := workflow.Evaluate(p.WorkflowSnapshot())
		if err != nil {
			return dto.DailyReportResponse{}, err
		}
		row := rowFor(p.UlpUnit)
		power := powerVA(p)
		var nominal int64
		if p.NominalPembayaran != nil {
			nominal = *p.NominalPembayaran
		}
		if inPeriod(p.RequestDate) {
			row.Received++
			if w := weekOf(p.RequestDate); w != nil {
				w.Received++
			}
		}
		if p.TanggalPembayaran != nil && inPeriod(*p.TanggalPembayaran) {
			report.Summary.PaymentsReceived += nominal
			row.Payments += nominal
		}
		if p.EnergizeStatus != nil && *p.EnergizeStatus == "temporary" {
			report.Attention.TemporaryEnergize++
		}

		finishedAt := nodeCompletedAt(p, workflow.Selesai)
		returnedAt := nodeCompletedAt(p, workflow.NPS)
		endedBeforeStart := func(t *time.Time) bool { return t != nil && businessday.Date(*t).Before(start) }
		if businessday.Date(p.RequestDate).Before(start) &&
			!(evaluated.Status == workflow.Finished && endedBeforeStart(finishedAt)) &&
			!(evaluated.Status == workflow.Returned && endedBeforeStart(returnedAt)) {
			report.Summary.ActiveAtStart++
		}

		switch evaluated.Status {
		case workflow.Finished:
			if finishedAt == nil {
				break
			}
			if d := businessday.Date(*finishedAt); !d.Before(prevStart) && d.Before(prevEnd) {
				report.Summary.ConnectedVAPrev += power
			}
			if !inPeriod(*finishedAt) {
				break
			}
			report.Summary.Completed++
			if p.JenisPermohonan == rbac.JenisPermohonanPerubahanDaya {
				report.Summary.CompletedPD++
			} else {
				report.Summary.CompletedPB++
			}
			report.Summary.ConnectedVA += power
			row.Completed++
			row.ConnectedVA += power
			if w := weekOf(*finishedAt); w != nil {
				w.Completed++
			}
			if days, ok := phaseDurations(p, *finishedAt); ok {
				if phases[p.UlpUnit] == nil {
					phases[p.UlpUnit] = &phaseSum{}
				}
				if connections[p.JenisSambungan] == nil {
					connections[p.JenisSambungan] = &phaseSum{}
				}
				for _, acc := range []*phaseSum{phases[p.UlpUnit], &phaseTotal, connections[p.JenisSambungan]} {
					acc.count++
					for i := range days {
						acc.days[i] += days[i]
					}
				}
			}
		case workflow.Returned:
			if returnedAt != nil && inPeriod(*returnedAt) {
				if w := weekOf(*returnedAt); w != nil {
					w.Returned++
				}
			}
		case workflow.Active:
			report.Summary.Active++
			report.Summary.ActivePowerVA += power
			report.Profile.Payments += nominal
			row.Active++
			stage := min(max(int(evaluated.CurrentStage), 1), 7) - 1
			report.Stages[stage].Total++
			switch _, sla := aggregateSLA(p.WorkflowNodes, evaluated, now); sla {
			case "overdue":
				report.Stages[stage].Overdue++
				report.Summary.Overdue++
				row.Overdue++
				overdueByUlp[p.UlpUnit]++
			case "due_soon":
				report.Stages[stage].DueSoon++
			default:
				report.Stages[stage].OnTime++
			}

			if p.TanggalPembayaran != nil {
				paid := p.TanggalPembayaran.Format(day)
				if age := hplDays(&paid, evaluated.Status, p.WorkflowNodes, "", now); age != nil {
					bucket := 4
					for i, limit := range []int{5, 10, 20, 50} {
						if *age <= limit {
							bucket = i
							break
						}
					}
					ages[bucket].Count++
				}
			}
			activeByConnection[p.JenisSambungan]++
			if p.Priority != nil && *p.Priority == "High" {
				report.Profile.HighPriority++
			}
			if p.KebutuhanTiang != nil && *p.KebutuhanTiang {
				report.Profile.PolesRequired++
			}
			if p.PerluPdkb != nil && *p.PerluPdkb {
				report.Profile.PDKBRequired++
			}

			worst := dto.ReportOverdue{}
			for _, n := range p.WorkflowNodes {
				code := workflow.Code(n.WorkflowNode)
				state := evaluated.Nodes[code]
				if state != workflow.Available && state != workflow.InProgress {
					continue
				}
				owner, ok := workflow.Owner(code, p.JenisSambungan)
				if !ok {
					continue
				}
				owned := roleFor(owner)
				owned.Open++
				if slaStatus(n, state, now) != "overdue" {
					continue
				}
				owned.Overdue++
				if vendor := vendorUnits[p.ID.String()+owner]; vendor != "" {
					if overdueVendors[owner] == nil {
						overdueVendors[owner] = map[string]int{}
					}
					overdueVendors[owner][vendor]++
				}
				if remaining, _ := nodeRemaining(n, now); remaining != nil && -*remaining > worst.DaysLate {
					worst = dto.ReportOverdue{
						ID: p.ID.String(), NoPermohonan: p.NoPermohonan, PelangganNama: p.PelangganNama,
						UlpUnit: p.UlpUnit, JenisSambungan: p.JenisSambungan, PowerVA: power,
						WorkflowNode: n.WorkflowNode, Stage: n.StageNumber, OwnerRole: owner, DaysLate: -*remaining,
					}
				}
			}
			if worst.ID != "" {
				report.Overdue = append(report.Overdue, worst)
			}
		}
	}

	report.Summary.OnTimeRate = onTimeRate(report.Summary.Active, report.Summary.Overdue)
	sort.SliceStable(report.Overdue, func(i, j int) bool {
		if report.Overdue[i].DaysLate != report.Overdue[j].DaysLate {
			return report.Overdue[i].DaysLate > report.Overdue[j].DaysLate
		}
		return report.Overdue[i].NoPermohonan < report.Overdue[j].NoPermohonan
	})
	report.Overdue = report.Overdue[:min(len(report.Overdue), 5)]

	for _, u := range units {
		row := ulpRows[u]
		row.OnTimeRate = onTimeRate(row.Active, row.Overdue)
		report.UlpRows = append(report.UlpRows, *row)
		report.UlpTotal.Active += row.Active
		report.UlpTotal.Received += row.Received
		report.UlpTotal.Completed += row.Completed
		report.UlpTotal.ConnectedVA += row.ConnectedVA
		report.UlpTotal.Payments += row.Payments
		report.UlpTotal.Overdue += row.Overdue
		if phases[u] != nil {
			report.Phases.Rows = append(report.Phases.Rows, phases[u].row(u))
		}
	}
	report.UlpTotal.OnTimeRate = onTimeRate(report.UlpTotal.Active, report.UlpTotal.Overdue)
	report.Phases.Total = phaseTotal.row("")
	for _, jenis := range rbac.AllJenisSambungan {
		report.Profile.Connections = append(report.Profile.Connections, dto.ReportBucket{Label: jenis, Count: activeByConnection[jenis]})
		if acc := connections[jenis]; acc != nil {
			report.Phases.ByConnection = append(report.Phases.ByConnection, dto.ReportConnectionDuration{
				JenisSambungan: jenis, Count: acc.count, AverageDays: acc.row("").Total, TargetDays: targets[jenis],
			})
		}
	}
	report.Profile.Ages = ages

	for top, count := range overdueByUlp {
		if count > report.Attention.OverdueTopUlpCount || (count == report.Attention.OverdueTopUlpCount && top < report.Attention.OverdueTopUlp) {
			report.Attention.OverdueTopUlp, report.Attention.OverdueTopUlpCount = top, count
		}
	}

	workdays := previousWorkdays(now, reportAverageDays+1)
	report.Roles.Date = workdays[0].Format(day)
	users := map[string]bool{}
	earlier := 0
	for _, c := range src.Completions {
		d := businessday.Date(c.CreatedAt)
		if d.Equal(workdays[0]) {
			roleFor(c.Role).Completed++
			report.Roles.Completed++
			users[c.Actor.String()] = true
			continue
		}
		for _, w := range workdays[1:] {
			if d.Equal(w) {
				roleFor(c.Role).Average++
				earlier++
				break
			}
		}
	}
	report.Roles.Users = len(users)
	report.Roles.Average = round1(float64(earlier) / reportAverageDays)
	for _, r := range roleRows {
		r.Average = round1(r.Average / reportAverageDays)
		report.Roles.Rows = append(report.Roles.Rows, *r)
		if r.Overdue > report.Attention.OverdueTopOwnerCount || (r.Overdue > 0 && r.Overdue == report.Attention.OverdueTopOwnerCount && r.Role < report.Attention.OverdueTopOwner) {
			report.Attention.OverdueTopOwner, report.Attention.OverdueTopOwnerCount = r.Role, r.Overdue
		}
	}
	sort.Slice(report.Roles.Rows, func(i, j int) bool {
		a, b := report.Roles.Rows[i], report.Roles.Rows[j]
		if a.Open != b.Open {
			return a.Open > b.Open
		}
		if a.Completed != b.Completed {
			return a.Completed > b.Completed
		}
		return a.Role < b.Role
	})
	topVendorCount := 0
	for vendor, count := range overdueVendors[report.Attention.OverdueTopOwner] {
		if count > topVendorCount || (count == topVendorCount && vendor < report.Attention.OverdueTopVendor) {
			report.Attention.OverdueTopVendor, topVendorCount = vendor, count
		}
	}

	report.Attention.Drafts = int(src.Drafts)
	if src.OldestDraft != nil {
		if days, err := businessday.Remaining(now, *src.OldestDraft); err == nil {
			report.Attention.OldestDraftDays = &days
		}
	}
	return report, nil
}
