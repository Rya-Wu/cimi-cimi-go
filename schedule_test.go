package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestScheduleListSeesFileWrittenDuringChat(t *testing.T) {
	dir := t.TempDir()
	s := newScheduleStore(dir)
	path := filepath.Join(dir, "schedule.json")
	body := []byte(`{"version":1,"tasks":[{"id":"sch-from-chat","session_id":"s","title":"对话新建","prompt":"提醒","kind":"after","status":"active","scheduled_at":"2026-11-27T00:00:00Z"}]}`)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	all := s.List()
	if len(all) != 1 || all[0].Title != "对话新建" {
		t.Fatalf("list = %+v", all)
	}
}

func TestScheduleStoreCreateListDelete(t *testing.T) {
	dir := t.TempDir()
	s := newScheduleStore(dir)
	task, err := s.Create("ses-1", "早检", "检查构建", "after", scheduleCreateOpts{AfterSeconds: 3600})
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "active" || task.Kind != "after" || task.Title != "早检" {
		t.Fatalf("task = %+v", task)
	}
	all := s.List()
	if len(all) != 1 || all[0].ID != task.ID {
		t.Fatalf("list = %+v", all)
	}
	if !s.Delete(task.ID) {
		t.Fatal("delete failed")
	}
	if len(s.List()) != 0 {
		t.Fatal("expected empty after delete")
	}
}

func TestScheduleDailyAndEvery(t *testing.T) {
	s := newScheduleStore(t.TempDir())
	daily, err := s.Create("ses", "日报", "汇总日报", "daily", scheduleCreateOpts{
		Time: "09:00", TimeZone: "Asia/Shanghai",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scheduleFrequency(daily), "天") {
		t.Fatalf("freq = %q", scheduleFrequency(daily))
	}
	every, err := s.Create("ses", "心跳", "ping", "every", scheduleCreateOpts{EverySeconds: 3600})
	if err != nil {
		t.Fatal(err)
	}
	if scheduleFrequency(every) != "每 1 小时一次" {
		t.Fatalf("freq = %q", scheduleFrequency(every))
	}
}

func TestSchedulePageSidebarAndDetail(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "列出文件夹")
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.sched.Create(ses.Meta.ID, "每早检查构建状态", "检查 CI 构建是否通过并回复结果", "daily", scheduleCreateOpts{
		Time: "09:00", TimeZone: "Asia/Shanghai",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.sched.Create(ses.Meta.ID, "周五汇总周报", "写周报", "weekly", scheduleCreateOpts{
		Time: "18:00", TimeZone: "Asia/Shanghai", Weekdays: []int{5},
	})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("定时任务") {
		t.Fatalf("sidebar missing 定时任务: %v", tt.Texts())
	}
	if err := tt.Click("定时任务"); err != nil {
		t.Fatalf("open schedule: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.page != "schedule" || !tt.HasText("新建") || !tt.HasText("全部") {
		t.Fatalf("schedule page: page=%s texts=%v", a.page, tt.Texts())
	}
	if !tt.HasText("每早检查构建状态") || !tt.HasText("周五汇总周报") || !tt.HasText("立即执行") {
		t.Fatalf("task rows missing: %v", tt.Texts())
	}

	a.schedSelected = task.ID
	tt.Frame()
	if !tt.HasText("任务详情") || !tt.HasText("检查 CI 构建是否通过并回复结果") || !tt.HasText("已开启") {
		t.Fatalf("detail missing: %v", tt.Texts())
	}
	if !tt.HasText("规则") || !tt.HasText("任务运行记录") || !tt.HasText("编辑") {
		t.Fatalf("detail actions missing: %v", tt.Texts())
	}
}

func TestScheduleAsiaShanghaiZoneLoads(t *testing.T) {
	s := newScheduleStore(t.TempDir())
	daily, err := s.Create("ses", "日报", "汇总", "daily", scheduleCreateOpts{
		Time: "09:00", TimeZone: "Asia/Shanghai",
	})
	if err != nil {
		t.Fatalf("daily Asia/Shanghai: %v", err)
	}
	if daily.TimeZone != "Asia/Shanghai" || daily.Time != "09:00:00" {
		t.Fatalf("daily = %+v", daily)
	}
	weekly, err := s.Create("ses", "周报", "汇总", "weekly", scheduleCreateOpts{
		Time: "18:00", TimeZone: "Asia/Shanghai", Weekdays: []int{1, 3, 5},
	})
	if err != nil {
		t.Fatalf("weekly Asia/Shanghai: %v", err)
	}
	if weekly.TimeZone != "Asia/Shanghai" || len(weekly.Weekdays) != 3 {
		t.Fatalf("weekly = %+v", weekly)
	}
}

func TestScheduleListClickShowsDetailNotEdit(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "编辑会话")
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.sched.Create(ses.Meta.ID, "原标题", "原内容", "daily", scheduleCreateOpts{
		Time: "09:00", TimeZone: "Asia/Shanghai",
	})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	a.openSchedulePage()
	tt.Frame()
	if err := tt.Click("原标题"); err != nil {
		t.Fatalf("click task: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.schedSelected != task.ID {
		t.Fatalf("selected=%q want %q", a.schedSelected, task.ID)
	}
	if a.schedCreateOpen {
		t.Fatal("list click must not open edit modal")
	}
	if !tt.HasText("任务详情") || !tt.HasText("原内容") {
		t.Fatalf("detail missing: %v", tt.Texts())
	}
	if err := tt.Click("编辑"); err != nil {
		t.Fatalf("detail edit: %v", err)
	}
	tt.Frame()
	if !a.schedCreateOpen || a.schedEditingID != task.ID {
		t.Fatalf("edit modal: open=%v editing=%q", a.schedCreateOpen, a.schedEditingID)
	}
	a.schedNewTitle = "新标题"
	a.schedNewPrompt = "新内容"
	a.schedNewTime = "10:30"
	updated, err := a.submitScheduleCreate()
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != task.ID || updated.Title != "新标题" || updated.Prompt != "新内容" || updated.Time != "10:30:00" {
		t.Fatalf("updated = %+v", updated)
	}
	other, err := a.store.New(a.cfg.WorkDir, "标准", "另一个会话")
	if err != nil {
		t.Fatal(err)
	}
	a.refreshSessions()
	a.schedEditingID = task.ID
	a.schedNewTitle = updated.Title
	a.schedNewPrompt = updated.Prompt
	a.schedNewKind = 1
	a.schedNewTime = "10:30"
	a.schedNewSession = other.Meta.ID
	moved, err := a.submitScheduleCreate()
	if err != nil {
		t.Fatal(err)
	}
	if moved.SessionID != other.Meta.ID {
		t.Fatalf("session = %s want %s", moved.SessionID, other.Meta.ID)
	}
}

func TestScheduleHistoryJumpToChat(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "跳转会话")
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.sched.Create(ses.Meta.ID, "提醒", "检查构建", "after", scheduleCreateOpts{AfterSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	needle := scheduleDeliveryNeedle(task.Title, task.Prompt)
	deliveredAt := time.Now().UTC().Format(time.RFC3339)
	ses.AppendEvent("user", map[string]any{
		"text": needle, "schedule_id": task.ID, "schedule_delivered_at": deliveredAt,
	})
	a.sched.mu.Lock()
	for i := range a.sched.file.Tasks {
		if a.sched.file.Tasks[i].ID == task.ID {
			a.sched.file.Tasks[i].History = []ScheduleDelivery{{
				ScheduledAt: task.ScheduledAt,
				DeliveredAt: deliveredAt,
				Prompt:      task.Prompt,
			}}
		}
	}
	_ = a.sched.saveLocked()
	a.sched.mu.Unlock()

	got, _ := a.sched.Get(task.ID)
	a.jumpToScheduleDelivery(got, got.History[0])
	if a.page != "chat" || a.selectedID != ses.Meta.ID {
		t.Fatalf("page=%s selected=%s", a.page, a.selectedID)
	}
	if a.schedHighlightID == 0 {
		t.Fatal("expected highlighted message")
	}
	found := false
	for _, m := range a.msgs {
		if m.id == a.schedHighlightID && m.scheduleID == task.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("highlight id=%d not in msgs", a.schedHighlightID)
	}
}

func TestScheduleNewOpensManualForm(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "关联会话")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	a.openSchedulePage()
	tt.Frame()
	if err := tt.Click("新建定时任务"); err != nil {
		if err2 := tt.Click("新建"); err2 != nil {
			t.Fatalf("new: %v / %v texts=%v", err, err2, tt.Texts())
		}
	}
	tt.Frame()
	if !a.schedCreateOpen {
		t.Fatal("create form should open")
	}
	if a.page != "schedule" {
		t.Fatalf("should stay on schedule page, got %s", a.page)
	}
	if !tt.HasText("任务名称") || !tt.HasText("定时任务内容") || !tt.HasText("提醒频率") {
		t.Fatalf("form fields missing: %v", tt.Texts())
	}
	a.schedNewTitle = "手动提醒"
	a.schedNewPrompt = "检查构建状态"
	a.schedNewKind = 0
	a.schedNewAt = time.Now().Add(2 * time.Hour).Format("2006-01-02 15:04")
	a.schedNewSession = ses.Meta.ID
	task, err := a.submitScheduleCreate()
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "手动提醒" || task.Kind != "at" || task.SessionID != ses.Meta.ID {
		t.Fatalf("task = %+v", task)
	}
	if len(a.sched.List()) != 1 {
		t.Fatalf("list len = %d", len(a.sched.List()))
	}
}

func TestScheduleCreateDailyWeeklyEvery(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "表单会话")
	if err != nil {
		t.Fatal(err)
	}
	a.schedNewSession = ses.Meta.ID
	a.schedNewPrompt = "日报"
	a.schedNewKind = 1
	a.schedNewTime = "09:30"
	daily, err := a.submitScheduleCreate()
	if err != nil || daily.Kind != "daily" {
		t.Fatalf("daily: %+v err=%v", daily, err)
	}

	a.schedNewPrompt = "工作日巡检"
	a.schedNewKind = 2
	a.schedNewTime = "09:00"
	workdays, err := a.submitScheduleCreate()
	if err != nil || workdays.Kind != "workdays" || len(workdays.Weekdays) != 5 {
		t.Fatalf("workdays: %+v err=%v", workdays, err)
	}

	a.schedNewPrompt = "周报"
	a.schedNewKind = 3
	a.schedNewTime = "18:00"
	a.schedNewWeekdays = [7]bool{false, false, false, false, true, false, false}
	weekly, err := a.submitScheduleCreate()
	if err != nil || weekly.Kind != "weekly" || len(weekly.Weekdays) != 1 || weekly.Weekdays[0] != 5 {
		t.Fatalf("weekly: %+v err=%v", weekly, err)
	}

	a.schedNewPrompt = "心跳"
	a.schedNewKind = 4
	a.schedNewEvery = "2"
	a.schedNewEveryUnit = 1
	every, err := a.submitScheduleCreate()
	if err != nil || every.Kind != "every" || every.EverySeconds != 7200 {
		t.Fatalf("every: %+v err=%v", every, err)
	}
}

func TestScheduleToolsCreateListDelete(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "工具会话")
	if err != nil {
		t.Fatal(err)
	}
	out, failed := a.scheduleCreateTool(ses.Meta.ID, `{"title":"提醒","prompt":"提交代码审查","kind":"after","after_seconds":120}`)
	if failed || !strings.Contains(out, `"id"`) {
		t.Fatalf("create: %s failed=%v", out, failed)
	}
	list, failed := a.scheduleListTool(ses.Meta.ID)
	if failed || !strings.Contains(list, "提交代码审查") {
		t.Fatalf("list: %s failed=%v", list, failed)
	}
	id := a.sched.List()[0].ID
	out, failed = a.scheduleDeleteTool(`{"id":"` + id + `"}`)
	if failed || !strings.Contains(out, "deleted") {
		t.Fatalf("delete: %s failed=%v", out, failed)
	}
}

func TestScheduleBackgroundQueuesAgentTurn(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = "sk-test-key"
	front, err := a.store.New(a.cfg.WorkDir, "标准", "前台会话")
	if err != nil {
		t.Fatal(err)
	}
	a.loadSession(front.Meta.ID)
	target, err := a.store.New(a.cfg.WorkDir, "标准", "定时会话")
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.sched.Create(target.Meta.ID, "后台投递", "请汇报状态", "after", scheduleCreateOpts{AfterSeconds: 60})
	if err != nil {
		t.Fatal(err)
	}
	a.deliverOneSchedule(task, time.Now().UTC())
	opened, err := a.store.Open(target.Meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(opened.LoadHistory()) != 0 {
		t.Fatal("background deliver must not pre-save history; agent RunMessage owns it")
	}
	if !a.schedBGRunning && len(a.schedBGQueue) == 0 {
		t.Fatal("expected background agent start or queue")
	}
	// Stop any in-flight fake-key run so the test process exits cleanly.
	a.schedBGQueue = nil
}

func TestScheduleDeliverMarksInactive(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "投递会话")
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.sched.Create(ses.Meta.ID, "一次性", "到点提醒", "at", scheduleCreateOpts{
		At: time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
	})
	// Create rejects past `at`; seed via store mutation instead.
	if err == nil {
		t.Fatal("expected past at to fail")
	}
	task, err = a.sched.Create(ses.Meta.ID, "一次性", "到点提醒", "after", scheduleCreateOpts{AfterSeconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Force due.
	a.sched.mu.Lock()
	for i := range a.sched.file.Tasks {
		if a.sched.file.Tasks[i].ID == task.ID {
			a.sched.file.Tasks[i].ScheduledAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
		}
	}
	_ = a.sched.saveLocked()
	a.sched.mu.Unlock()

	a.deliverDueSchedules()
	got, ok := a.sched.Get(task.ID)
	if !ok || got.Status != "inactive" {
		t.Fatalf("after deliver: ok=%v status=%q hist=%d", ok, got.Status, len(got.History))
	}
	if len(got.History) == 0 {
		t.Fatal("expected delivery history")
	}
}
