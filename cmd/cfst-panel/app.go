package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XIU2/CloudflareSpeedTest/utils"
)

const (
	resultFileName = "result.csv"
	apiFileName    = "addressesapi.txt"
	configFileName = "panel_config.json"
	maxLogLines    = 2000
	watchExitGrace = 8 * time.Second
)

var supportedPorts = []int{443, 2053, 2083, 2087, 2096, 8443}

// Config 面板的全部可配置项（同时持久化到 panel_config.json）。
type Config struct {
	Mode             string   `json:"mode"`
	Port             int      `json:"port"`
	RandomPort       bool     `json:"randomPort"`
	Threads          int      `json:"threads"`
	PingTimes        int      `json:"pingTimes"`
	DownloadCount    int      `json:"downloadCount"`
	DownloadTime     int      `json:"downloadTime"`
	URL              string   `json:"url"`
	DisableDownload  bool     `json:"disableDownload"`
	Countries        []string `json:"countries"`
	Regions          []string `json:"regions"`
	MaxTotal         int      `json:"maxTotal"`
	MaxCountry       int      `json:"maxCountry"`
	MaxRegion        int      `json:"maxRegion"`
	ExtraArgs        string   `json:"extraArgs"`
	ScheduleEnabled  bool     `json:"scheduleEnabled"`
	ScheduleInterval int      `json:"scheduleInterval"`
	GitAutoPush      bool     `json:"gitAutoPush"`
	GitRepo          string   `json:"gitRepo"`
	GitFile          string   `json:"gitFile"`
	GitMessage       string   `json:"gitMessage"`
}

func defaultConfig() Config {
	return Config{
		Mode:             "httping",
		Port:             443,
		Threads:          200,
		PingTimes:        4,
		DownloadCount:    10,
		DownloadTime:     10,
		URL:              "https://cf.xiu2.xyz/url",
		ScheduleInterval: 60,
		GitFile:          apiFileName,
		GitMessage:       "update addressesapi",
	}
}

func normalizeStringList(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	return utils.ParseList(strings.Join(items, ","))
}

func normalizeConfig(c Config) Config {
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	if c.Mode == "" {
		c.Mode = "httping"
	}
	if c.Port <= 0 {
		c.Port = 443
	}
	if c.Threads <= 0 {
		c.Threads = 200
	}
	if c.PingTimes <= 0 {
		c.PingTimes = 4
	}
	if c.DownloadCount <= 0 {
		c.DownloadCount = 10
	}
	if c.DownloadTime <= 0 {
		c.DownloadTime = 10
	}
	c.URL = strings.TrimSpace(c.URL)
	if c.URL == "" {
		c.URL = "https://cf.xiu2.xyz/url"
	}
	if c.ScheduleInterval <= 0 {
		c.ScheduleInterval = 60
	}
	c.Countries = normalizeStringList(c.Countries)
	c.Regions = normalizeStringList(c.Regions)
	c.ExtraArgs = strings.TrimSpace(c.ExtraArgs)
	c.GitRepo = strings.TrimSpace(c.GitRepo)
	c.GitFile = strings.TrimSpace(c.GitFile)
	if c.GitFile == "" {
		c.GitFile = apiFileName
	}
	c.GitMessage = strings.TrimSpace(c.GitMessage)
	if c.GitMessage == "" {
		c.GitMessage = "update addressesapi"
	}
	return c
}

func validateConfig(c Config) error {
	if c.Mode != "httping" && c.Mode != "tcping" {
		return fmt.Errorf("测速模式无效: %s（仅支持 httping / tcping）", c.Mode)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("端口必须在 1~65535 之间")
	}
	if c.Threads < 1 || c.Threads > 1000 {
		return fmt.Errorf("延迟测速线程必须在 1~1000 之间")
	}
	if c.PingTimes < 1 || c.PingTimes > 100 {
		return fmt.Errorf("延迟测速次数必须在 1~100 之间")
	}
	if c.DownloadCount < 1 || c.DownloadCount > 10000 {
		return fmt.Errorf("下载测速数量必须在 1~10000 之间")
	}
	if c.DownloadTime < 1 || c.DownloadTime > 3600 {
		return fmt.Errorf("下载测速时间必须在 1~3600 秒之间")
	}
	if !strings.HasPrefix(c.URL, "http://") && !strings.HasPrefix(c.URL, "https://") {
		return fmt.Errorf("测速地址必须以 http:// 或 https:// 开头")
	}
	if c.MaxTotal < 0 || c.MaxCountry < 0 || c.MaxRegion < 0 {
		return fmt.Errorf("数量限制不能为负数")
	}
	if c.ScheduleInterval < 1 {
		return fmt.Errorf("定时任务间隔必须大于等于 1 分钟")
	}
	if _, err := splitExtraArgs(c.ExtraArgs); err != nil {
		return err
	}
	return nil
}

type RunState struct {
	Running         bool
	RunID           int64
	Status          string
	StartedAt       time.Time
	FinishedAt      time.Time
	ExitCode        int
	Error           string
	Progress        string
	ProgressCurrent int
	ProgressTotal   int
	ActualPort      int
	Logs            []string
	LogBase         int
	LogTotal        int
	StopRequested   bool
}

type App struct {
	dir           string
	cfstPath      string
	mu            sync.Mutex
	cfg           Config
	state         RunState
	nextRun       time.Time
	runCmd        *exec.Cmd
	stopRequested bool
	lastGit       string
	gitBusy       bool
	gitMu         sync.Mutex

	watchMu        sync.Mutex
	watchers       int
	hadWatcher     bool
	watchExitTimer *time.Timer
	noExit         bool
	quitCh         chan struct{}
	quitOnce       sync.Once
}

func NewApp(dir string) (*App, error) {
	cfstPath := ""
	for _, name := range []string{"cfst.exe", "cfst"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			cfstPath = p
			break
		}
	}
	if cfstPath == "" {
		return nil, fmt.Errorf("工作目录中找不到 cfst.exe: %s", dir)
	}
	helpCmd := exec.Command(cfstPath, "-h")
	hideChildWindow(helpCmd)
	helpOut, _ := helpCmd.CombinedOutput()
	if !strings.Contains(string(helpOut), "-oapi") {
		return nil, fmt.Errorf("找到的 cfst.exe 不是升级版（缺少 -oapi 参数），请将升级版 cfst.exe 放到工作目录: %s", dir)
	}

	app := &App{
		dir:      dir,
		cfstPath: cfstPath,
		cfg:      defaultConfig(),
		state:    RunState{Status: "idle"},
		quitCh:   make(chan struct{}),
	}

	if data, err := os.ReadFile(filepath.Join(dir, configFileName)); err == nil {
		cfg := defaultConfig()
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Printf("配置文件解析失败，使用默认配置: %v", err)
		} else {
			cfg = normalizeConfig(cfg)
			if err := validateConfig(cfg); err != nil {
				log.Printf("配置文件无效，使用默认配置: %v", err)
			} else {
				app.cfg = cfg
			}
		}
	}
	if app.cfg.ScheduleEnabled {
		app.nextRun = time.Now().Add(time.Duration(app.cfg.ScheduleInterval) * time.Minute)
	}
	go app.schedulerLoop()
	return app, nil
}

func (a *App) Shutdown() {
	a.mu.Lock()
	cmd := a.runCmd
	a.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (a *App) routes(assets fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/meta", a.handleMeta)
	mux.HandleFunc("/api/config", a.handleConfig)
	mux.HandleFunc("/api/run", a.handleRun)
	mux.HandleFunc("/api/stop", a.handleStop)
	mux.HandleFunc("/api/state", a.handleState)
	mux.HandleFunc("/api/watch", a.handleWatch)
	mux.HandleFunc("/api/results", a.handleResults)
	mux.HandleFunc("/api/file", a.handleFile)
	mux.HandleFunc("/api/git/push", a.handleGitPush)
	mux.HandleFunc("/api/open-folder", a.handleOpenFolder)
	mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			http.Error(w, "找不到面板页面", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": message})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "请求方法不支持")
}

func (a *App) handleMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	countries, regions := utils.ColoChoices()
	writeJSON(w, map[string]any{
		"countries":  countries,
		"regions":    regions,
		"ports":      supportedPorts,
		"version":    panelVersion,
		"workDir":    a.dir,
		"resultFile": resultFileName,
		"apiFile":    apiFileName,
		"defaults":   defaultConfig(),
	})
}

func (a *App) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		cfg := a.cfg
		a.mu.Unlock()
		writeJSON(w, cfg)
	case http.MethodPost:
		var cfg Config
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, "配置格式错误: "+err.Error())
			return
		}
		cfg = normalizeConfig(cfg)
		if err := validateConfig(cfg); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.setConfig(cfg, true); err != nil {
			writeError(w, http.StatusInternalServerError, "保存配置失败: "+err.Error())
			return
		}
		writeJSON(w, map[string]any{
			"ok":      true,
			"config":  cfg,
			"nextRun": a.nextRunString(),
		})
	default:
		methodNotAllowed(w)
	}
}

func (a *App) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var cfg Config
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cfg); err != nil {
		writeError(w, http.StatusBadRequest, "配置格式错误: "+err.Error())
		return
	}
	cfg = normalizeConfig(cfg)
	if err := validateConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := a.setConfig(cfg, true); err != nil {
		writeError(w, http.StatusInternalServerError, "保存配置失败: "+err.Error())
		return
	}
	runID, err := a.startRun(cfg)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "runId": runID})
}

func (a *App) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if err := a.stopRun(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	after := 0
	if raw := r.URL.Query().Get("log_after"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			after = n
		}
	}
	writeJSON(w, a.snapshot(after))
}

// handleWatch 为浏览器页面提供 SSE 长连接，用于判断页面是否已关闭。
func (a *App) handleWatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "当前 HTTP 连接不支持 SSE")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	a.watchConnected()
	defer a.watchDisconnected()

	if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.quitCh:
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *App) Quit() <-chan struct{} {
	return a.quitCh
}

func (a *App) watchConnected() {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	a.watchers++
	a.hadWatcher = true
	if a.watchExitTimer != nil {
		a.watchExitTimer.Stop()
		a.watchExitTimer = nil
	}
}

func (a *App) watchDisconnected() {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	if a.watchers > 0 {
		a.watchers--
	}
	if a.watchers == 0 && a.hadWatcher && !a.noExit {
		if a.watchExitTimer != nil {
			a.watchExitTimer.Stop()
		}
		a.watchExitTimer = time.AfterFunc(watchExitGrace, a.maybeWatchExit)
	}
}

func (a *App) maybeWatchExit() {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	a.watchExitTimer = nil
	if a.watchers == 0 && a.hadWatcher && !a.noExit {
		a.quitOnce.Do(func() {
			close(a.quitCh)
		})
	}
}

func (a *App) handleResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, a.loadResults())
}

func (a *App) handleFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	name := r.URL.Query().Get("name")
	if name != resultFileName && name != apiFileName {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filepath.Join(a.dir, name))
	if err != nil {
		writeError(w, http.StatusNotFound, "文件不存在: "+name)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	download := r.URL.Query().Get("download")
	if download == "1" || strings.EqualFold(download, "true") {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	_, _ = w.Write(data)
}

func (a *App) handleGitPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var cfg Config
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &cfg); err != nil {
			writeError(w, http.StatusBadRequest, "配置格式错误: "+err.Error())
			return
		}
		cfg = normalizeConfig(cfg)
		if err := validateConfig(cfg); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.setConfig(cfg, true); err != nil {
			writeError(w, http.StatusInternalServerError, "保存配置失败: "+err.Error())
			return
		}
	} else {
		a.mu.Lock()
		cfg = a.cfg
		a.mu.Unlock()
	}
	output, err := a.pushGit(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "message": output})
}

func (a *App) handleOpenFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", a.dir)
	case "darwin":
		cmd = exec.Command("open", a.dir)
	default:
		cmd = exec.Command("xdg-open", a.dir)
	}
	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, "打开目录失败: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) setConfig(cfg Config, save bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.cfg
	a.cfg = cfg
	if save {
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(a.dir, configFileName), append(data, '\n'), 0644); err != nil {
			return err
		}
	}
	if !cfg.ScheduleEnabled {
		a.nextRun = time.Time{}
	} else if !old.ScheduleEnabled || old.ScheduleInterval != cfg.ScheduleInterval || a.nextRun.IsZero() {
		a.nextRun = time.Now().Add(time.Duration(cfg.ScheduleInterval) * time.Minute)
	}
	return nil
}

func (a *App) nextRunString() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.nextRun.IsZero() {
		return ""
	}
	return a.nextRun.Format(time.RFC3339)
}

type StateDTO struct {
	Running         bool     `json:"running"`
	RunID           int64    `json:"runId"`
	Status          string   `json:"status"`
	StartedAt       string   `json:"startedAt"`
	FinishedAt      string   `json:"finishedAt"`
	ExitCode        int      `json:"exitCode"`
	Error           string   `json:"error"`
	Progress        string   `json:"progress"`
	ProgressCurrent int      `json:"progressCurrent"`
	ProgressTotal   int      `json:"progressTotal"`
	ActualPort      int      `json:"actualPort"`
	Logs            []string `json:"logs"`
	LogNext         int      `json:"logNext"`
	LogBase         int      `json:"logBase"`
	LogTotal        int      `json:"logTotal"`
	NextRun         string   `json:"nextRun"`
	ScheduleEnabled bool     `json:"scheduleEnabled"`
	LastGit         string   `json:"lastGit"`
	GitBusy         bool     `json:"gitBusy"`
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (a *App) snapshot(after int) StateDTO {
	a.mu.Lock()
	defer a.mu.Unlock()

	base := a.state.LogBase
	if after < base {
		after = base
	}
	if after < 0 {
		after = 0
	}
	start := after - base
	if start < 0 {
		start = 0
	}
	if start > len(a.state.Logs) {
		start = len(a.state.Logs)
	}
	logs := make([]string, 0)
	if start < len(a.state.Logs) {
		logs = append(logs, a.state.Logs[start:]...)
	}
	total := a.state.LogBase + len(a.state.Logs)
	nextRun := ""
	if !a.nextRun.IsZero() {
		nextRun = a.nextRun.Format(time.RFC3339)
	}
	return StateDTO{
		Running:         a.state.Running,
		RunID:           a.state.RunID,
		Status:          a.state.Status,
		StartedAt:       formatTime(a.state.StartedAt),
		FinishedAt:      formatTime(a.state.FinishedAt),
		ExitCode:        a.state.ExitCode,
		Error:           a.state.Error,
		Progress:        a.state.Progress,
		ProgressCurrent: a.state.ProgressCurrent,
		ProgressTotal:   a.state.ProgressTotal,
		ActualPort:      a.state.ActualPort,
		Logs:            logs,
		LogNext:         total,
		LogBase:         a.state.LogBase,
		LogTotal:        total,
		NextRun:         nextRun,
		ScheduleEnabled: a.cfg.ScheduleEnabled,
		LastGit:         a.lastGit,
		GitBusy:         a.gitBusy,
	}
}

func (a *App) appendLogLocked(line string) {
	line = strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(line) == "" {
		return
	}
	a.state.Logs = append(a.state.Logs, line)
	if len(a.state.Logs) > maxLogLines {
		drop := len(a.state.Logs) - maxLogLines
		a.state.Logs = a.state.Logs[drop:]
		a.state.LogBase += drop
	}
	a.state.LogTotal = a.state.LogBase + len(a.state.Logs)
}

func (a *App) appendLog(line string) {
	a.mu.Lock()
	a.appendLogLocked(line)
	a.mu.Unlock()
}

func (a *App) appendLogText(prefix, text string) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		a.appendLog(prefix + line)
	}
}

func (a *App) schedulerLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		a.mu.Lock()
		cfg := a.cfg
		due := cfg.ScheduleEnabled && !a.state.Running && !a.nextRun.IsZero() && !time.Now().Before(a.nextRun)
		if due {
			// 先推迟下一次触发，避免启动失败时每 5 秒重试
			a.nextRun = time.Now().Add(time.Duration(cfg.ScheduleInterval) * time.Minute)
		}
		a.mu.Unlock()
		if due {
			if _, err := a.startRun(cfg); err != nil {
				a.appendLog("[定时任务] 启动失败: " + err.Error())
			} else {
				a.appendLog("[定时任务] 已自动开始测速")
			}
		}
	}
}

func (a *App) setLastGit(message string) {
	a.mu.Lock()
	a.lastGit = message
	a.mu.Unlock()
}

func (a *App) setGitBusy(busy bool) {
	a.mu.Lock()
	a.gitBusy = busy
	a.mu.Unlock()
}

var errNoRunning = errors.New("当前没有运行中的测速任务")
