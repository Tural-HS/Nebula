package server

import (
	"bytes"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/tableexport"
)

// Request performance (ADR-0127): admins see every member's numbers, a
// member only their own. Routes are under /workspaces/{workspace}.
func (a *api) requestStatsRoutes(r chi.Router) {
	admin := r.With(requireRole(store.RoleAdmin))
	admin.Get("/member-requests/stats", a.requestStats)
	admin.Get("/member-requests/stats/export", a.exportRequestStats)
	admin.Get("/member-requests/stats/users/{userID}/requests", a.requestStatsDetail)
	r.With(requireRole(store.RoleMember)).Get("/member-requests/stats/me", a.myRequestStats)
	// The score's weights and norms (ADR-0128).
	admin.Get("/member-requests/score-settings", a.getScoreSettings)
	admin.Put("/member-requests/score-settings", a.putScoreSettings)
}

func (a *api) getScoreSettings(w http.ResponseWriter, r *http.Request) {
	out, err := a.store.GetScoreSettings(r.Context(), workspaceFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) putScoreSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OnTimeWeight   *int `json:"on_time_weight"`
		ResponseWeight *int `json:"response_weight"`
		QualityWeight  *int `json:"quality_weight"`
		UrgentNormMin  *int `json:"urgent_response_min"`
		NormalNormMin  *int `json:"normal_response_min"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	for _, f := range []struct {
		name string
		v    *int
	}{{"on_time_weight", body.OnTimeWeight}, {"response_weight", body.ResponseWeight}, {"quality_weight", body.QualityWeight},
		{"urgent_response_min", body.UrgentNormMin}, {"normal_response_min", body.NormalNormMin}} {
		if f.v == nil {
			a.fail(w, r, &store.ValidationError{Field: f.name, Message: "is required"})
			return
		}
	}
	out, err := a.store.SetScoreSettings(r.Context(), workspaceFrom(r).ID, principal(r).UserID, store.ScoreSettings{
		OnTimeWeight: *body.OnTimeWeight, ResponseWeight: *body.ResponseWeight, QualityWeight: *body.QualityWeight,
		UrgentNormMin: *body.UrgentNormMin, NormalNormMin: *body.NormalNormMin,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// statsPeriod reads ?from=&to= (YYYY-MM-DD, inclusive).
func (a *api) statsPeriod(w http.ResponseWriter, r *http.Request) (store.StatsPeriod, bool) {
	q, ok := strictQuery(w, r)
	if !ok {
		return store.StatsPeriod{}, false
	}
	p, err := store.ParseStatsPeriod(q.Get("from"), q.Get("to"))
	if err != nil {
		a.fail(w, r, err)
		return store.StatsPeriod{}, false
	}
	return p, true
}

func (a *api) requestStats(w http.ResponseWriter, r *http.Request) {
	p, ok := a.statsPeriod(w, r)
	if !ok {
		return
	}
	out, err := a.store.RequestStatsFor(r.Context(), workspaceFrom(r).ID, p, uuid.Nil, time.Now())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) myRequestStats(w http.ResponseWriter, r *http.Request) {
	p, ok := a.statsPeriod(w, r)
	if !ok {
		return
	}
	out, err := a.store.RequestStatsFor(r.Context(), workspaceFrom(r).ID, p, principal(r).UserID, time.Now())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) requestStatsDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := a.uuidParam(w, r, "userID")
	if !ok {
		return
	}
	p, ok := a.statsPeriod(w, r)
	if !ok {
		return
	}
	list, err := a.store.RequestStatsDetail(r.Context(), workspaceFrom(r).ID, user, principal(r).UserID, p, time.Now())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": list})
}

// statsHeaders are the export's column titles per UI language (ADR-0025).
var statsHeaders = map[string][]string{
	"az": {"Əməkdaş", "Alıb", "Həll edib", "Açıq", "İndi gecikən", "Vaxtında", "Gecikmiş", "Üzrlü", "Yenidən açılıb",
		"Vaxtında həll %", "İlk cavab, median (s:dq)", "İlk cavab, orta (s:dq)", "Həll, median (s:dq)", "Həll, orta (s:dq)", "Gözləmə (s:dq)",
		"Fasilə sayı", "Reaksiya normada %", "Keyfiyyət %", "Ümumi bal %"},
	"en": {"Employee", "Received", "Resolved", "Open", "Overdue now", "On time", "Late", "Excused", "Reopened",
		"On-time %", "First response, median (h:mm)", "First response, average (h:mm)", "Resolution, median (h:mm)", "Resolution, average (h:mm)", "Waiting (h:mm)",
		"Pauses", "Response within norm %", "Quality %", "Overall score %"},
	"tr": {"Çalışan", "Aldı", "Çözdü", "Açık", "Şu an geciken", "Zamanında", "Gecikmiş", "Mazur", "Yeniden açıldı",
		"Zamanında çözüm %", "İlk yanıt, medyan (s:dk)", "İlk yanıt, ortalama (s:dk)", "Çözüm, medyan (s:dk)", "Çözüm, ortalama (s:dk)", "Bekleme (s:dk)",
		"Bekleme sayısı", "Normda tepki %", "Kalite %", "Genel puan %"},
	"ru": {"Сотрудник", "Получено", "Решено", "Открыто", "Просрочено сейчас", "Вовремя", "С опозданием", "Уважительно", "Открыто снова",
		"Решено вовремя, %", "Первый ответ, медиана (ч:мм)", "Первый ответ, среднее (ч:мм)", "Решение, медиана (ч:мм)", "Решение, среднее (ч:мм)", "Ожидание (ч:мм)",
		"Пауз", "Реакция в норме, %", "Качество, %", "Общий балл, %"},
}

var statsTotalLabel = map[string]string{"az": "Cəmi", "en": "Total", "tr": "Toplam", "ru": "Итого"}

func hm(m *int) tableexport.Cell {
	if m == nil {
		return tableexport.Cell{}
	}
	return tableexport.TextCell(fmt.Sprintf("%d:%02d", *m/60, *m%60))
}

// pctCell rounds a percentage to one decimal; empty when there is none.
func pctCell(v *float64) tableexport.Cell {
	if v == nil {
		return tableexport.Cell{}
	}
	return tableexport.NumberCell(float64(int(*v*10+0.5)) / 10)
}

func statsRowCells(row store.RequestStatsRow, name string) []tableexport.Cell {
	pct := pctCell(row.OnTimePct)
	paused := row.PausedMinutes
	return []tableexport.Cell{
		tableexport.TextCell(name),
		tableexport.NumberCell(float64(row.Received)), tableexport.NumberCell(float64(row.Resolved)),
		tableexport.NumberCell(float64(row.Open)), tableexport.NumberCell(float64(row.OverdueNow)),
		tableexport.NumberCell(float64(row.OnTime)), tableexport.NumberCell(float64(row.Late)),
		tableexport.NumberCell(float64(row.Excused)), tableexport.NumberCell(float64(row.Reopened)),
		pct, hm(row.ResponseMedian), hm(row.ResponseAvg), hm(row.ResolutionMed), hm(row.ResolutionAvg), hm(&paused),
		tableexport.NumberCell(float64(row.Pauses)), pctCell(row.ResponsePct), pctCell(row.QualityPct), pctCell(row.Score),
	}
}

// exportRequestStats: the panel's table as .xlsx (?lang=az|en|tr|ru).
func (a *api) exportRequestStats(w http.ResponseWriter, r *http.Request) {
	q, ok := strictQuery(w, r)
	if !ok {
		return
	}
	lang := q.Get("lang")
	if lang == "" {
		lang = "az"
	}
	headers, ok := statsHeaders[lang]
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_request", "lang must be az, en, tr or ru")
		return
	}
	p, err := store.ParseStatsPeriod(q.Get("from"), q.Get("to"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	ws := workspaceFrom(r)
	stats, err := a.store.RequestStatsFor(r.Context(), ws.ID, p, uuid.Nil, time.Now())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var buf bytes.Buffer
	xw, err := tableexport.NewXLSX(&buf, tableexport.XLSXOptions{Sheet: stats.From + " – " + stats.To, MaxBytes: maxXLSXBytes})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	cols := make([]tableexport.Column, len(headers))
	for i, h := range headers {
		cols[i] = tableexport.Column{Header: h, Kind: tableexport.Text}
		if (i >= 1 && i <= 9) || i >= 15 {
			cols[i].Kind = tableexport.Number
		}
	}
	if err := xw.Header(cols); err != nil {
		a.fail(w, r, err)
		return
	}
	for _, row := range stats.Rows {
		if err := xw.Row(statsRowCells(row, row.DisplayName)); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	if err := xw.Row(statsRowCells(stats.Total, statsTotalLabel[lang])); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := xw.Close(); err != nil {
		a.fail(w, r, err)
		return
	}
	setExportHeaders(w.Header(), "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"requests", ws.Name, stats.From+"_"+stats.To, "xlsx")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
