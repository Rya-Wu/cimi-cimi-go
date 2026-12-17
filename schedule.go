package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	// Embed IANA zoneinfo so LoadLocation("Asia/Shanghai") works on Windows hosts
	// that do not ship a zoneinfo database.
	_ "time/tzdata"
	cimui "mygo-harness/internal/ui"
)

// ScheduleTask is one retained Host reminder bound to its original Session.
type ScheduleTask struct {
	ID          string `json:"id"`
	SessionID   string `json:"session_id"`
	Title       string `json:"title"`
	Prompt      string `json:"prompt"`
	Kind        string `json:"kind"` // after | at | every | daily | workdays | weekly
	Status      string `json:"status"` // active | inactive
	ScheduledAt string `json:"scheduled_at"` // RFC3339 UTC
	// AfterSeconds is set for kind=after (creation delay; display only).
	AfterSeconds int `json:"after_seconds,omitempty"`
	// EverySeconds is set for kind=every (≥60).
	EverySeconds int `json:"every_seconds,omitempty"`
	// Time is local HH:mm:ss for daily/weekly.
	Time string `json:"time,omitempty"`
	// TimeZone is an IANA zone for daily/weekly/at wall-clock rules.
	TimeZone string `json:"time_zone,omitempty"`
	// Weekdays are ISO weekdays (Mon=1 … Sun=7) for weekly rules.
	Weekdays []int                 `json:"weekdays,omitempty"`
	History  []ScheduleDelivery    `json:"history,omitempty"`
	Created  time.Time             `json:"created_at"`
	Updated  time.Time             `json:"updated_at"`
}

// ScheduleDelivery is one inbox delivery acknowledgment.
type ScheduleDelivery struct {
	ScheduledAt string `json:"scheduled_at"`
	DeliveredAt string `json:"delivered_at"`
	Prompt      string `json:"prompt,omitempty"`
}

type scheduleFile struct {
	Version int            `json:"version"`
	Tasks   []ScheduleTask `json:"tasks"`
}

// ScheduleStore persists reminders under <profiles>/schedule.json.
type ScheduleStore struct {
	path     string
	mu       sync.Mutex
	file     scheduleFile
	loadedAt time.Time
}

func newScheduleStore(profilesRoot string) *ScheduleStore {
	s := &ScheduleStore{path: filepath.Join(profilesRoot, "schedule.json")}
	s.load()
	return s
}

func (s *ScheduleStore) load() {
	s.file = scheduleFile{Version: 1}
	st, err := os.Stat(s.path)
	if err != nil {
		return
	}
	s.readFileLocked(st)
}

// reloadLocked picks up a schedule.json written outside this store, such as
// by the agent during a chat, so the tasks page does not wait for a restart.
func (s *ScheduleStore) reloadLocked() {
	st, err := os.Stat(s.path)
	if err != nil {
		return
	}
	if !s.loadedAt.IsZero() && !st.ModTime().After(s.loadedAt) {
		return
	}
	s.readFileLocked(st)
}

func (s *ScheduleStore) readFileLocked(st os.FileInfo) {
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var f scheduleFile
	if json.Unmarshal(b, &f) != nil {
		s.loadedAt = st.ModTime()
		return
	}
	if f.Version == 0 {
		f.Version = 1
	}
	for i := range f.Tasks {
		if f.Tasks[i].Status == "" {
			f.Tasks[i].Status = "active"
		}
	}
	s.file = f
	s.loadedAt = st.ModTime()
}

func (s *ScheduleStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.file, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, b, 0o600); err != nil {
		return err
	}
	if st, err := os.Stat(s.path); err == nil {
		s.loadedAt = st.ModTime()
	}
	return nil
}

func (s *ScheduleStore) List() []ScheduleTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	out := append([]ScheduleTask(nil), s.file.Tasks...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].ScheduledAt < out[j].ScheduledAt
	})
	return out
}

func (s *ScheduleStore) Get(id string) (ScheduleTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	for _, t := range s.file.Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return ScheduleTask{}, false
}

func newScheduleID() string {
	return "sch-" + time.Now().Format("20060102-150405") + fmt.Sprintf("-%04x", time.Now().UnixNano()&0xffff)
}

func clampTitle(title, prompt string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = cimui.Ellipsis(strings.TrimSpace(prompt), 40)
	}
	if title == "" {
		title = "定时任务"
	}
	if len([]rune(title)) > 120 {
		title = string([]rune(title)[:120])
	}
	return title
}

// Create adds an active reminder. kind is after|at|every|daily|weekly.
func (s *ScheduleStore) Create(sessionID, title, prompt, kind string, opts scheduleCreateOpts) (ScheduleTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ScheduleTask{}, fmt.Errorf("prompt is required")
	}
	if strings.TrimSpace(sessionID) == "" {
		return ScheduleTask{}, fmt.Errorf("session_id is required")
	}
	now := time.Now().UTC()
	task := ScheduleTask{
		ID:        newScheduleID(),
		SessionID: sessionID,
		Title:     clampTitle(title, prompt),
		Prompt:    prompt,
		Status:    "active",
		Created:   now,
		Updated:   now,
	}
	if err := applyScheduleRule(&task, kind, opts, now); err != nil {
		return ScheduleTask{}, err
	}
	s.file.Tasks = append(s.file.Tasks, task)
	if err := s.saveLocked(); err != nil {
		return ScheduleTask{}, err
	}
	return task, nil
}

// Update rewrites an active reminder's content and schedule rule.
func (s *ScheduleStore) Update(id, sessionID, title, prompt, kind string, opts scheduleCreateOpts) (ScheduleTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ScheduleTask{}, fmt.Errorf("prompt is required")
	}
	if strings.TrimSpace(sessionID) == "" {
		return ScheduleTask{}, fmt.Errorf("session_id is required")
	}
	now := time.Now().UTC()
	for i := range s.file.Tasks {
		t := &s.file.Tasks[i]
		if t.ID != id {
			continue
		}
		if t.Status != "active" {
			return ScheduleTask{}, fmt.Errorf("task is inactive")
		}
		t.SessionID = sessionID
		t.Title = clampTitle(title, prompt)
		t.Prompt = prompt
		if err := applyScheduleRule(t, kind, opts, now); err != nil {
			return ScheduleTask{}, err
		}
		t.Updated = now
		if err := s.saveLocked(); err != nil {
			return ScheduleTask{}, err
		}
		return *t, nil
	}
	return ScheduleTask{}, fmt.Errorf("task not found")
}

// applyScheduleRule sets kind-specific fields and the next ScheduledAt.
func applyScheduleRule(task *ScheduleTask, kind string, opts scheduleCreateOpts, now time.Time) error {
	task.Kind = kind
	task.AfterSeconds = 0
	task.EverySeconds = 0
	task.Time = ""
	task.TimeZone = ""
	task.Weekdays = nil
	switch kind {
	case "after":
		if opts.AfterSeconds < 1 {
			return fmt.Errorf("after_seconds must be ≥ 1")
		}
		task.AfterSeconds = opts.AfterSeconds
		task.ScheduledAt = now.Add(time.Duration(opts.AfterSeconds) * time.Second).Format(time.RFC3339)
	case "at":
		at, err := parseScheduleAt(opts.At, opts.TimeZone)
		if err != nil {
			return err
		}
		if !at.After(now) {
			return fmt.Errorf("at must be in the future")
		}
		task.ScheduledAt = at.UTC().Format(time.RFC3339)
		task.TimeZone = strings.TrimSpace(opts.TimeZone)
	case "every":
		if opts.EverySeconds < 60 {
			return fmt.Errorf("every_seconds must be ≥ 60")
		}
		task.EverySeconds = opts.EverySeconds
		task.ScheduledAt = now.Add(time.Duration(opts.EverySeconds) * time.Second).Format(time.RFC3339)
	case "daily":
		loc, zone, err := resolveZoneLocation(opts.TimeZone)
		if err != nil {
			return err
		}
		clock, err := parseLocalClock(opts.Time)
		if err != nil {
			return err
		}
		task.Time = clock
		task.TimeZone = zone
		next, err := nextDaily(now, clock, loc)
		if err != nil {
			return err
		}
		task.ScheduledAt = next.UTC().Format(time.RFC3339)
	case "workdays":
		loc, zone, err := resolveZoneLocation(opts.TimeZone)
		if err != nil {
			return err
		}
		clock, err := parseLocalClock(opts.Time)
		if err != nil {
			return err
		}
		days := workdayISOWeekdays()
		task.Time = clock
		task.TimeZone = zone
		task.Weekdays = days
		next, err := nextWeekly(now, clock, days, loc)
		if err != nil {
			return err
		}
		task.ScheduledAt = next.UTC().Format(time.RFC3339)
	case "weekly":
		loc, zone, err := resolveZoneLocation(opts.TimeZone)
		if err != nil {
			return err
		}
		clock, err := parseLocalClock(opts.Time)
		if err != nil {
			return err
		}
		days := normalizeWeekdays(opts.Weekdays)
		if len(days) == 0 {
			return fmt.Errorf("weekdays required")
		}
		task.Time = clock
		task.TimeZone = zone
		task.Weekdays = days
		next, err := nextWeekly(now, clock, days, loc)
		if err != nil {
			return err
		}
		task.ScheduledAt = next.UTC().Format(time.RFC3339)
	default:
		return fmt.Errorf("unsupported kind %q", kind)
	}
	return nil
}

type scheduleCreateOpts struct {
	AfterSeconds int
	EverySeconds int
	At           string
	Time         string
	TimeZone     string
	Weekdays     []int
}

func (s *ScheduleStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	for i, t := range s.file.Tasks {
		if t.ID == id {
			s.file.Tasks = append(s.file.Tasks[:i], s.file.Tasks[i+1:]...)
			_ = s.saveLocked()
			return true
		}
	}
	return false
}

// UpdateTiming changes an active task's next run and optional rule fields.
func (s *ScheduleStore) UpdateTiming(id string, scheduledAt time.Time, title, prompt string, everySeconds int) (ScheduleTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	for i := range s.file.Tasks {
		t := &s.file.Tasks[i]
		if t.ID != id {
			continue
		}
		if t.Status != "active" {
			return ScheduleTask{}, fmt.Errorf("task is inactive")
		}
		if !scheduledAt.IsZero() {
			if !scheduledAt.After(time.Now().UTC()) {
				return ScheduleTask{}, fmt.Errorf("scheduled_at must be in the future")
			}
			t.ScheduledAt = scheduledAt.UTC().Format(time.RFC3339)
			if t.Kind == "after" {
				t.Kind = "at"
				t.AfterSeconds = 0
			}
		}
		if title = strings.TrimSpace(title); title != "" {
			t.Title = clampTitle(title, t.Prompt)
		}
		if prompt = strings.TrimSpace(prompt); prompt != "" {
			t.Prompt = prompt
		}
		if everySeconds >= 60 && t.Kind == "every" {
			t.EverySeconds = everySeconds
		}
		t.Updated = time.Now().UTC()
		if err := s.saveLocked(); err != nil {
			return ScheduleTask{}, err
		}
		return *t, nil
	}
	return ScheduleTask{}, fmt.Errorf("task not found")
}

func (s *ScheduleStore) markDelivered(id string, occurrence time.Time, prompt string) (ScheduleTask, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadLocked()
	for i := range s.file.Tasks {
		t := &s.file.Tasks[i]
		if t.ID != id {
			continue
		}
		now := time.Now().UTC()
		deliveredAt := now.Format(time.RFC3339)
		rec := ScheduleDelivery{
			ScheduledAt: occurrence.UTC().Format(time.RFC3339),
			DeliveredAt: deliveredAt,
			Prompt:      prompt,
		}
		t.History = append([]ScheduleDelivery{rec}, t.History...)
		if len(t.History) > 50 {
			t.History = t.History[:50]
		}
		switch t.Kind {
		case "after", "at":
			t.Status = "inactive"
		case "every":
			sec := t.EverySeconds
			if sec < 60 {
				sec = 60
			}
			t.ScheduledAt = now.Add(time.Duration(sec) * time.Second).Format(time.RFC3339)
		case "daily":
			loc := loadZone(t.TimeZone)
			if next, err := nextDaily(now, t.Time, loc); err == nil {
				t.ScheduledAt = next.UTC().Format(time.RFC3339)
			} else {
				t.Status = "inactive"
			}
		case "workdays", "weekly":
			days := t.Weekdays
			if t.Kind == "workdays" {
				days = workdayISOWeekdays()
			}
			loc := loadZone(t.TimeZone)
			if next, err := nextWeekly(now, t.Time, days, loc); err == nil {
				t.ScheduledAt = next.UTC().Format(time.RFC3339)
			} else {
				t.Status = "inactive"
			}
		default:
			t.Status = "inactive"
		}
		t.Updated = now
		_ = s.saveLocked()
		return *t, deliveredAt, true
	}
	return ScheduleTask{}, "", false
}

func systemZone() string {
	if loc := time.Local; loc != nil {
		if name := loc.String(); name != "" && name != "Local" {
			return name
		}
	}
	return "Asia/Shanghai"
}

// resolveZoneLocation loads an IANA zone for wall-clock rules.
// Empty / "Local" resolve to the host system zone. When LoadLocation fails for
// the system zone (rare without embedded tzdata), wall-clock Local is used.
func resolveZoneLocation(name string) (*time.Location, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "Local") {
		name = systemZone()
	}
	loc, err := time.LoadLocation(name)
	if err == nil {
		return loc, name, nil
	}
	if name == systemZone() {
		return time.Local, name, nil
	}
	return nil, "", fmt.Errorf("invalid time_zone: %w", err)
}

func loadZone(name string) *time.Location {
	loc, _, err := resolveZoneLocation(name)
	if err != nil {
		return time.Local
	}
	return loc
}

func parseLocalClock(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("time is required")
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return "", fmt.Errorf("time must be HH:mm or HH:mm:ss")
	}
	var h, m, sec int
	if _, err := fmt.Sscanf(parts[0], "%d", &h); err != nil || h < 0 || h > 23 {
		return "", fmt.Errorf("invalid hour")
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &m); err != nil || m < 0 || m > 59 {
		return "", fmt.Errorf("invalid minute")
	}
	if len(parts) == 3 {
		if _, err := fmt.Sscanf(parts[2], "%d", &sec); err != nil || sec < 0 || sec > 59 {
			return "", fmt.Errorf("invalid second")
		}
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec), nil
}

func parseScheduleAt(at, zone string) (time.Time, error) {
	at = strings.TrimSpace(at)
	if at == "" {
		return time.Time{}, fmt.Errorf("at is required")
	}
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		return t, nil
	}
	loc := loadZone(zone)
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
	} {
		if t, err := time.ParseInLocation(layout, at, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse at %q", at)
}

func nextDaily(now time.Time, clock string, loc *time.Location) (time.Time, error) {
	var h, m, sec int
	if _, err := fmt.Sscanf(clock, "%d:%d:%d", &h, &m, &sec); err != nil {
		return time.Time{}, fmt.Errorf("bad clock")
	}
	local := now.In(loc)
	candidate := time.Date(local.Year(), local.Month(), local.Day(), h, m, sec, 0, loc)
	if !candidate.After(local) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate, nil
}

func normalizeWeekdays(days []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, d := range days {
		if d < 1 || d > 7 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Ints(out)
	return out
}

func nextWeekly(now time.Time, clock string, weekdays []int, loc *time.Location) (time.Time, error) {
	days := normalizeWeekdays(weekdays)
	if len(days) == 0 {
		return time.Time{}, fmt.Errorf("weekdays required")
	}
	var h, m, sec int
	if _, err := fmt.Sscanf(clock, "%d:%d:%d", &h, &m, &sec); err != nil {
		return time.Time{}, fmt.Errorf("bad clock")
	}
	local := now.In(loc)
	for i := 0; i < 8; i++ {
		day := local.AddDate(0, 0, i)
		iso := int(day.Weekday())
		if iso == 0 {
			iso = 7
		}
		ok := false
		for _, d := range days {
			if d == iso {
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		candidate := time.Date(day.Year(), day.Month(), day.Day(), h, m, sec, 0, loc)
		if candidate.After(local) {
			return candidate, nil
		}
	}
	return time.Time{}, fmt.Errorf("no next weekly occurrence")
}

func scheduleFrequency(t ScheduleTask) string {
	switch t.Kind {
	case "after", "at":
		return "仅执行一次"
	case "every":
		sec := t.EverySeconds
		if sec <= 0 {
			return "按固定间隔"
		}
		if sec%86400 == 0 {
			n := sec / 86400
			return fmt.Sprintf("每 %d 天一次", n)
		}
		if sec%3600 == 0 {
			n := sec / 3600
			return fmt.Sprintf("每 %d 小时一次", n)
		}
		if sec%60 == 0 {
			n := sec / 60
			return fmt.Sprintf("每 %d 分钟一次", n)
		}
		return fmt.Sprintf("每 %d 秒一次", sec)
	case "daily":
		clock := strings.TrimSuffix(t.Time, ":00")
		if t.TimeZone != "" && t.TimeZone != systemZone() {
			return fmt.Sprintf("每天 %s（%s）", clock, t.TimeZone)
		}
		return "每 1 天一次"
	case "workdays":
		clock := strings.TrimSuffix(t.Time, ":00")
		if clock != "" {
			return "每个工作日 " + clock
		}
		return "每个工作日"
	case "weekly":
		if len(t.Weekdays) == 1 {
			return fmt.Sprintf("每 1 周一次（周%s）", weekdayCN(t.Weekdays[0]))
		}
		return "每 1 周一次"
	default:
		return t.Kind
	}
}

// workdayISOWeekdays is Mon–Fri (ISO 1–5).
func workdayISOWeekdays() []int {
	return []int{1, 2, 3, 4, 5}
}

func weekdayCN(d int) string {
	names := []string{"", "一", "二", "三", "四", "五", "六", "日"}
	if d >= 1 && d <= 7 {
		return names[d]
	}
	return "?"
}

func formatNextRun(scheduledAt string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, scheduledAt)
	if err != nil {
		return scheduledAt
	}
	local := t.In(time.Local)
	abs := local.Format("01-02 15:04")
	today := now.In(time.Local)
	y1, m1, d1 := local.Date()
	y2, m2, d2 := today.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		abs = "今天 " + local.Format("15:04")
	case y1 == y2 && m1 == m2 && d1 == d2+1:
		abs = "明天 " + local.Format("15:04")
	}
	diff := t.Sub(now)
	rel := ""
	switch {
	case diff < 0:
		rel = "已逾期"
	case diff < time.Minute:
		rel = "即将执行"
	case diff < time.Hour:
		rel = fmt.Sprintf("%d 分钟后", int(diff.Minutes()))
	case diff < 48*time.Hour:
		rel = fmt.Sprintf("%d 小时后", int(diff.Hours()))
	default:
		rel = fmt.Sprintf("%d 天后", int(diff.Hours()/24))
	}
	return abs + "（" + rel + "）"
}

func formatNextRunShort(scheduledAt string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, scheduledAt)
	if err != nil {
		return scheduledAt
	}
	local := t.In(time.Local)
	today := now.In(time.Local)
	y1, m1, d1 := local.Date()
	y2, m2, d2 := today.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "今天 " + local.Format("15:04")
	case y1 == y2 && m1 == m2 && d1 == d2+1:
		return "明天 " + local.Format("15:04")
	default:
		return local.Format("01-02 15:04")
	}
}
