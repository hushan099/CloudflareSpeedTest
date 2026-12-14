package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XIU2/CloudflareSpeedTest/utils"
)

var (
	progressRe  = regexp.MustCompile(`^\s*(\d+)\s*/\s*(\d+)\s*\[`)
	availableRe = regexp.MustCompile(`可用[:：]\s*(\d+)`)
	ansiRe      = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

var reservedExtraFlags = map[string]bool{
	"-o": true, "-oapi": true, "-p": true, "-tp": true, "-fmt": true,
}

// splitExtraArgs 按空白拆分高级参数，支持单引号和双引号包裹。
func splitExtraArgs(input string) ([]string, error) {
	var args []string
	var cur strings.Builder
	var quote rune
	started := false
	for _, r := range input {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			started = true
		case r == '\'' || r == '"':
			quote = r
			started = true
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if started {
				args = append(args, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("高级参数中的引号未闭合")
	}
	if started {
		args = append(args, cur.String())
	}
	return args, nil
}

// sanitizeExtraArgs 过滤掉会破坏面板固定输出文件管理的高级参数。
func sanitizeExtraArgs(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	skipNext := false
	for _, tok := range tokens {
		if skipNext {
			skipNext = false
			continue
		}
		name := tok
		hasValue := false
		if i := strings.IndexByte(tok, '='); i >= 0 {
			name = tok[:i]
			hasValue = true
		}
		if reservedExtraFlags[name] {
			if !hasValue {
				skipNext = true
			}
			continue
		}
		out = append(out, tok)
	}
	return out
}

func buildArgs(cfg Config, port int) ([]string, error) {
	args := []string{
		"-p", "0",
		"-tp", strconv.Itoa(port),
		"-n", strconv.Itoa(cfg.Threads),
		"-t", strconv.Itoa(cfg.PingTimes),
		"-dn", strconv.Itoa(cfg.DownloadCount),
		"-dt", strconv.Itoa(cfg.DownloadTime),
		"-url", cfg.URL,
		"-o", resultFileName,
		"-oapi", apiFileName,
	}
	if cfg.Mode == "httping" {
		args = append(args, "-httping")
	}
	if cfg.DisableDownload {
		args = append(args, "-dd")
	}
	if cfg.MaxTotal > 0 {
		args = append(args, "-max", strconv.Itoa(cfg.MaxTotal))
	}
	if cfg.MaxCountry > 0 {
		args = append(args, "-cmax", strconv.Itoa(cfg.MaxCountry))
	}
	if cfg.MaxRegion > 0 {
		args = append(args, "-rmax", strconv.Itoa(cfg.MaxRegion))
	}
	if len(cfg.Countries) > 0 {
		args = append(args, "-country", strings.Join(cfg.Countries, ","))
	}
	if len(cfg.Regions) > 0 {
		args = append(args, "-region", strings.Join(cfg.Regions, ","))
	}
	if strings.TrimSpace(cfg.ExtraArgs) != "" {
		tokens, err := splitExtraArgs(cfg.ExtraArgs)
		if err != nil {
			return nil, err
		}
		args = append(args, sanitizeExtraArgs(tokens)...)
	}
	return args, nil
}

func (a *App) startRun(cfg Config) (int64, error) {
	a.mu.Lock()
	if a.state.Running {
		a.mu.Unlock()
		return 0, errors.New("已有测速任务在运行，请等待完成或先停止")
	}
	port := cfg.Port
	if cfg.RandomPort {
		port = supportedPorts[rand.Intn(len(supportedPorts))]
	}
	args, err := buildArgs(cfg, port)
	if err != nil {
		a.mu.Unlock()
		return 0, err
	}
	_ = os.Remove(filepath.Join(a.dir, resultFileName))
	_ = os.Remove(filepath.Join(a.dir, apiFileName))

	a.state = RunState{
		Running:    true,
		RunID:      a.state.RunID + 1,
		Status:     "running",
		StartedAt:  time.Now(),
		ActualPort: port,
	}
	a.stopRequested = false

	cmd := exec.Command(a.cfstPath, args...)
	cmd.Dir = a.dir
	hideChildWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		a.state.Running = false
		a.state.Status = "error"
		a.state.Error = err.Error()
		a.mu.Unlock()
		return 0, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		a.state.Running = false
		a.state.Status = "error"
		a.state.Error = err.Error()
		a.mu.Unlock()
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		a.state.Running = false
		a.state.Status = "error"
		a.state.Error = err.Error()
		a.mu.Unlock()
		return 0, err
	}
	a.runCmd = cmd
	runID := a.state.RunID
	a.appendLogLocked("$ cfst.exe " + strings.Join(args, " "))
	a.mu.Unlock()

	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		a.scanPipe(stdout)
	}()
	go func() {
		defer readers.Done()
		a.scanPipe(stderr)
	}()
	go func() {
		readers.Wait()
		waitErr := cmd.Wait()
		a.finishRun(runID, waitErr, cfg)
	}()
	return runID, nil
}

func (a *App) stopRun() error {
	a.mu.Lock()
	if !a.state.Running || a.runCmd == nil {
		a.mu.Unlock()
		return errNoRunning
	}
	a.stopRequested = true
	a.state.StopRequested = true
	cmd := a.runCmd
	a.mu.Unlock()

	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	a.appendLog("收到停止请求，正在结束测速...")
	return nil
}

func (a *App) scanPipe(reader io.Reader) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	scanner.Split(splitCRorLF)
	for scanner.Scan() {
		line := strings.TrimSpace(ansiRe.ReplaceAllString(scanner.Text(), ""))
		if line == "" {
			continue
		}
		if match := progressRe.FindStringSubmatch(line); match != nil {
			current, _ := strconv.Atoi(match[1])
			total, _ := strconv.Atoi(match[2])
			progress := match[1] + " / " + match[2]
			if avail := availableRe.FindStringSubmatch(line); avail != nil {
				progress += "，可用: " + avail[1]
			}
			a.mu.Lock()
			a.state.Progress = progress
			a.state.ProgressCurrent = current
			a.state.ProgressTotal = total
			a.mu.Unlock()
			continue
		}
		a.appendLog(line)
	}
	if err := scanner.Err(); err != nil {
		a.appendLog("[日志] 读取子进程输出失败: " + err.Error())
	}
}

func splitCRorLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == '\n' || b == '\r' {
			advance = i + 1
			if b == '\r' && i+1 < len(data) && data[i+1] == '\n' {
				advance++
			}
			return advance, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func (a *App) finishRun(runID int64, waitErr error, cfg Config) {
	a.mu.Lock()
	if a.state.RunID != runID {
		a.mu.Unlock()
		return
	}
	stopped := a.stopRequested
	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	status := "success"
	errText := ""
	if stopped {
		status = "stopped"
		errText = "已手动停止"
	} else if waitErr != nil {
		status = "error"
		errText = waitErr.Error()
	}
	a.state.Running = false
	a.state.Status = status
	a.state.FinishedAt = time.Now()
	a.state.ExitCode = exitCode
	a.state.Error = errText
	a.state.Progress = ""
	a.state.ProgressCurrent = 0
	a.state.ProgressTotal = 0
	a.state.StopRequested = false
	a.runCmd = nil
	a.stopRequested = false
	if cfg.ScheduleEnabled && cfg.ScheduleInterval > 0 {
		a.nextRun = time.Now().Add(time.Duration(cfg.ScheduleInterval) * time.Minute)
	} else {
		a.nextRun = time.Time{}
	}
	a.mu.Unlock()

	switch status {
	case "success":
		a.appendLog("测速完成。")
	case "stopped":
		a.appendLog("测速已停止。")
	default:
		a.appendLog("测速失败: " + errText)
	}

	results := a.loadResults()
	if status == "success" {
		if !results.ResultExists || !results.APIExists {
			a.appendLog("[提示] 没有生成完整的输出文件（可能经过滤后没有符合条件的 IP）。")
		} else {
			a.appendLog(fmt.Sprintf("[结果] result.csv: %d 条，addressesapi.txt: %d 条。", len(results.Rows), results.APICount))
		}
		if cfg.GitAutoPush && strings.TrimSpace(cfg.GitRepo) != "" {
			go func() {
				_, _ = a.pushGit(cfg)
			}()
		}
	}
}

type ResultRow struct {
	IP        string  `json:"ip"`
	Sent      int     `json:"sent"`
	Received  int     `json:"received"`
	LossRate  float64 `json:"loss_rate"`
	LatencyMS float64 `json:"latency_ms"`
	SpeedMBps float64 `json:"speed_mbps"`
	Colo      string  `json:"colo"`
	ColoName  string  `json:"colo_name"`
	Country   string  `json:"country"`
	Region    string  `json:"region"`
}

type ResultsPayload struct {
	Rows          []ResultRow `json:"rows"`
	APICount      int         `json:"apiCount"`
	ResultExists  bool        `json:"resultExists"`
	APIExists     bool        `json:"apiExists"`
	WorkDir       string      `json:"workDir"`
	ResultModTime string      `json:"resultModTime"`
	APIModTime    string      `json:"apiModTime"`
	Error         string      `json:"error,omitempty"`
}

func (a *App) loadResults() ResultsPayload {
	payload := ResultsPayload{Rows: []ResultRow{}, WorkDir: a.dir}
	resultPath := filepath.Join(a.dir, resultFileName)
	if info, err := os.Stat(resultPath); err == nil {
		payload.ResultExists = true
		payload.ResultModTime = info.ModTime().Format(time.RFC3339)
		rows, err := parseResultCSV(resultPath)
		if err != nil {
			payload.Error = err.Error()
		} else {
			payload.Rows = rows
		}
	}
	apiPath := filepath.Join(a.dir, apiFileName)
	if info, err := os.Stat(apiPath); err == nil {
		payload.APIExists = true
		payload.APIModTime = info.ModTime().Format(time.RFC3339)
		if data, err := os.ReadFile(apiPath); err == nil {
			count := 0
			for _, line := range strings.Split(string(data), "\n") {
				if strings.TrimSpace(line) != "" {
					count++
				}
			}
			payload.APICount = count
		}
	}
	return payload
}

func parseResultCSV(path string) ([]ResultRow, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	rows := make([]ResultRow, 0, len(records))
	for i := 1; i < len(records); i++ {
		rec := records[i]
		if len(rec) < 7 {
			continue
		}
		sent, _ := strconv.Atoi(strings.TrimSpace(rec[1]))
		received, _ := strconv.Atoi(strings.TrimSpace(rec[2]))
		loss, _ := strconv.ParseFloat(strings.TrimSpace(rec[3]), 64)
		latency, _ := strconv.ParseFloat(strings.TrimSpace(rec[4]), 64)
		speed, _ := strconv.ParseFloat(strings.TrimSpace(rec[5]), 64)
		colo := strings.TrimSpace(rec[6])
		coloKey := colo
		if strings.EqualFold(coloKey, "N/A") {
			coloKey = ""
		}
		country, region, alias := utils.ColoParts(coloKey)
		rows = append(rows, ResultRow{
			IP:        strings.TrimSpace(rec[0]),
			Sent:      sent,
			Received:  received,
			LossRate:  loss,
			LatencyMS: latency,
			SpeedMBps: speed,
			Colo:      colo,
			ColoName:  alias,
			Country:   country,
			Region:    region,
		})
	}
	return rows, nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func runGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmdArgs := append([]string{"-C", dir, "-c", "http.schannelCheckRevoke=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	hideChildWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runGitClone(remote, dest string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-c", "http.schannelCheckRevoke=false", "clone", remote, dest)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	hideChildWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func isRemoteGitURL(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, prefix := range []string{"http://", "https://", "ssh://", "git://", "file://", "git@"} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func splitRepoPath(path string) []string {
	path = strings.ReplaceAll(path, "\\", "/")
	parts := make([]string, 0)
	for _, part := range strings.Split(path, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	return parts
}

// parseGitRemote 从常见 Git 地址中解析 host / owner / repo。
func parseGitRemote(raw string) (host, owner, repo string) {
	value := strings.TrimSpace(raw)
	if i := strings.IndexAny(value, "?#"); i >= 0 {
		value = value[:i]
	}
	value = strings.TrimRight(value, "/")
	value = strings.TrimSuffix(value, ".git")

	if !strings.Contains(value, "://") && strings.Contains(value, ":") {
		if i := strings.IndexByte(value, ':'); i >= 0 {
			hostPart := value[:i]
			pathPart := value[i+1:]
			if at := strings.LastIndex(hostPart, "@"); at >= 0 {
				hostPart = hostPart[at+1:]
			}
			parts := splitRepoPath(pathPart)
			if len(parts) >= 2 {
				owner, repo = parts[len(parts)-2], parts[len(parts)-1]
			} else if len(parts) == 1 {
				repo = parts[0]
			}
			return hostPart, owner, repo
		}
	}
	if strings.Contains(value, "://") {
		if parsed, err := url.Parse(value); err == nil {
			host = parsed.Hostname()
			parts := splitRepoPath(parsed.Path)
			if len(parts) >= 2 {
				owner, repo = parts[len(parts)-2], parts[len(parts)-1]
			} else if len(parts) == 1 {
				repo = parts[0]
			}
		}
	}
	return host, owner, repo
}

func sanitizeRepoSegment(value string) string {
	replacer := strings.NewReplacer(
		":", "_", "/", "_", "\\", "_", "*", "_", "?", "_",
		"\"", "_", "<", "_", ">", "_", "|", "_", " ", "_",
	)
	value = strings.Trim(replacer.Replace(value), "._ ")
	if value == "" {
		return "repo"
	}
	return value
}

func repoSlugFromURL(raw string) string {
	_, owner, repo := parseGitRemote(raw)
	if owner != "" && repo != "" {
		return sanitizeRepoSegment(owner + "-" + repo)
	}
	if repo != "" {
		return sanitizeRepoSegment(repo)
	}
	return "repo"
}

func defaultIdentityFromRemote(raw string) (name, email string) {
	host, owner, _ := parseGitRemote(raw)
	if owner == "" {
		return "", ""
	}
	name = owner
	if strings.EqualFold(host, "github.com") {
		email = owner + "@users.noreply.github.com"
	} else {
		email = owner + "@localhost"
	}
	return name, email
}

func (a *App) ensureGitIdentity(repo, fallbackName, fallbackEmail string) error {
	name, err := runGit(repo, "config", "user.name")
	if err != nil {
		name = ""
	}
	email, err := runGit(repo, "config", "user.email")
	if err != nil {
		email = ""
	}
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name != "" && email != "" {
		return nil
	}

	if fallbackName == "" || fallbackEmail == "" {
		if remoteOut, remoteErr := runGit(repo, "remote", "get-url", "origin"); remoteErr == nil {
			derivedName, derivedEmail := defaultIdentityFromRemote(strings.TrimSpace(remoteOut))
			if fallbackName == "" {
				fallbackName = derivedName
			}
			if fallbackEmail == "" {
				fallbackEmail = derivedEmail
			}
		}
	}
	if fallbackName == "" {
		fallbackName = "cfst-panel"
	}
	if fallbackEmail == "" {
		fallbackEmail = "cfst-panel@localhost"
	}

	if name == "" {
		out, err := runGit(repo, "config", "user.name", fallbackName)
		if err != nil {
			return fmt.Errorf("设置 Git user.name 失败: %v %s", err, strings.TrimSpace(out))
		}
		name = fallbackName
	}
	if email == "" {
		out, err := runGit(repo, "config", "user.email", fallbackEmail)
		if err != nil {
			return fmt.Errorf("设置 Git user.email 失败: %v %s", err, strings.TrimSpace(out))
		}
		email = fallbackEmail
	}
	a.appendLog(fmt.Sprintf("[Git] 未检测到 Git 提交身份，已自动设置本地仓库身份: %s <%s>", name, email))
	return nil
}

// pushGit 把 addressesapi.txt 复制到目标 Git 仓库并提交、推送。
func (a *App) pushGit(cfg Config) (string, error) {
	a.gitMu.Lock()
	defer a.gitMu.Unlock()
	a.setGitBusy(true)
	defer a.setGitBusy(false)

	fail := func(err error) (string, error) {
		a.setLastGit("上传失败: " + err.Error())
		a.appendLog("[Git] 上传失败: " + err.Error())
		return "", err
	}

	repoInput := strings.TrimSpace(cfg.GitRepo)
	if repoInput == "" {
		return fail(errors.New("未设置 Git 仓库地址或本地目录"))
	}

	var repo string
	var identityName, identityEmail string
	if isRemoteGitURL(repoInput) {
		// 远程地址：自动克隆到工作目录下的 .repos 中，后续直接复用
		identityName, identityEmail = defaultIdentityFromRemote(repoInput)
		cloneDir, err := filepath.Abs(filepath.Join(a.dir, ".repos", repoSlugFromURL(repoInput)))
		if err != nil {
			return fail(err)
		}
		if info, statErr := os.Stat(cloneDir); statErr != nil {
			if !os.IsNotExist(statErr) {
				return fail(statErr)
			}
			if err := os.MkdirAll(filepath.Dir(cloneDir), 0755); err != nil {
				return fail(err)
			}
			a.appendLog("[Git] 首次使用，正在克隆仓库: " + repoInput)
			cloneOut, cloneErr := runGitClone(repoInput, cloneDir)
			if cloneErr != nil {
				_ = os.RemoveAll(cloneDir)
				return fail(fmt.Errorf("git clone 失败: %v %s", cloneErr, strings.TrimSpace(cloneOut)))
			}
			a.appendLogText("[Git] ", cloneOut)
		} else if !info.IsDir() {
			return fail(fmt.Errorf("本地克隆路径不是目录: %s", cloneDir))
		}
		repo = cloneDir
	} else {
		if !filepath.IsAbs(repoInput) {
			repoInput = filepath.Join(a.dir, repoInput)
		}
		absRepo, err := filepath.Abs(repoInput)
		if err != nil {
			return fail(err)
		}
		info, err := os.Stat(absRepo)
		if err != nil || !info.IsDir() {
			return fail(fmt.Errorf("Git 仓库目录不存在: %s", absRepo))
		}
		repo = absRepo
	}
	checkOut, err := runGit(repo, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(checkOut) != "true" {
		return fail(fmt.Errorf("不是有效的 Git 工作区: %s %s", repo, strings.TrimSpace(checkOut)))
	}
	if err := a.ensureGitIdentity(repo, identityName, identityEmail); err != nil {
		return fail(err)
	}

	src := filepath.Join(a.dir, apiFileName)
	if _, err := os.Stat(src); err != nil {
		return fail(errors.New("没有可上传的 addressesapi.txt，请先运行测速"))
	}
	rel := strings.TrimSpace(cfg.GitFile)
	if rel == "" {
		rel = apiFileName
	}
	rel = filepath.Clean(rel)
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fail(errors.New("仓库内目标文件必须是仓库内的相对路径"))
	}
	dest := filepath.Join(repo, rel)
	relCheck, err := filepath.Rel(repo, dest)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return fail(errors.New("仓库内目标文件路径非法"))
	}
	relGit := filepath.ToSlash(rel)
	if err := copyFile(src, dest); err != nil {
		return fail(fmt.Errorf("复制 addressesapi.txt 失败: %v", err))
	}
	addOut, err := runGit(repo, "add", "--", relGit)
	if err != nil {
		return fail(fmt.Errorf("git add 失败: %v %s", err, strings.TrimSpace(addOut)))
	}
	if strings.TrimSpace(addOut) != "" {
		a.appendLogText("[Git] ", addOut)
	}

	committed := false
	commitOut := ""
	_, err = runGit(repo, "diff", "--cached", "--quiet")
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			msg := strings.TrimSpace(cfg.GitMessage)
			if msg == "" {
				msg = "update addressesapi"
			}
			commitOut, err = runGit(repo, "commit", "-m", msg)
			if err != nil {
				return fail(fmt.Errorf("git commit 失败: %v %s", err, strings.TrimSpace(commitOut)))
			}
			committed = true
		} else {
			return fail(fmt.Errorf("检查暂存区失败: %v", err))
		}
	}
	pushOut, err := runGit(repo, "push")
	if err != nil {
		return fail(fmt.Errorf("git push 失败: %v %s", err, strings.TrimSpace(pushOut)))
	}

	if strings.TrimSpace(commitOut) != "" {
		a.appendLogText("[Git] ", commitOut)
	}
	if strings.TrimSpace(pushOut) != "" {
		a.appendLogText("[Git] ", pushOut)
	}
	summary := "Git 上传完成"
	if committed {
		summary += "（已提交）"
	} else {
		summary += "（无新变更）"
	}
	summary += " " + time.Now().Format("2006-01-02 15:04:05")
	a.setLastGit(summary)
	a.appendLog("[Git] " + summary)
	combined := strings.TrimSpace(strings.Join([]string{commitOut, pushOut}, "\n"))
	if combined == "" {
		combined = summary
	}
	return combined, nil
}
