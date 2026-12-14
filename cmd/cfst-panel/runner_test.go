package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitExtraArgs(t *testing.T) {
	got, err := splitExtraArgs(`-n 100 -url "https://example.com/a b" -cfcolo HKG,LAX -x='y z'`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-n", "100", "-url", "https://example.com/a b", "-cfcolo", "HKG,LAX", "-x=y z"}
	if len(got) != len(want) {
		t.Fatalf("splitExtraArgs() = %v，期望 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitExtraArgs() = %v，期望 %v", got, want)
		}
	}
	if _, err := splitExtraArgs(`-url "unclosed`); err == nil {
		t.Fatal("未闭合引号应返回错误")
	}
}

func TestSanitizeExtraArgs(t *testing.T) {
	tokens := []string{"-o", "bad.csv", "-oapi=bad.txt", "-p", "10", "-tp", "2053", "-fmt", "json", "-n", "50", "-dd"}
	got := sanitizeExtraArgs(tokens)
	want := []string{"-n", "50", "-dd"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("sanitizeExtraArgs() = %v，期望 %v", got, want)
	}
}

func TestBuildArgs(t *testing.T) {
	cfg := normalizeConfig(Config{
		Mode:          "httping",
		Threads:       200,
		PingTimes:     4,
		DownloadCount: 10,
		DownloadTime:  10,
		URL:           "https://example.com/url",
		Countries:     []string{"美国", "日本"},
		Regions:       []string{"香港"},
		MaxTotal:      100,
		MaxCountry:    50,
		MaxRegion:     10,
		ExtraArgs:     `-o bad.csv -p 10 -tp 8443 -fmt json -n 50 -dd`,
	})
	args, err := buildArgs(cfg, 443)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, expected := range []string{
		"-o result.csv", "-oapi addressesapi.txt", "-tp 443", "-max 100",
		"-cmax 50", "-rmax 10", "-country 美国,日本", "-region 香港",
		"-n 50", "-dd", "-httping",
	} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("参数缺少 %q: %s", expected, joined)
		}
	}
	if strings.Contains(joined, "bad.csv") || strings.Contains(joined, "json") {
		t.Fatalf("高级参数中的保留参数未被过滤: %s", joined)
	}
	if countFlag(args, "-p") != 1 || args[flagIndex(args, "-p")+1] != "0" {
		t.Fatalf("-p 应固定为 0: %v", args)
	}
	if countFlag(args, "-o") != 1 || countFlag(args, "-oapi") != 1 {
		t.Fatalf("-o/-oapi 应只出现一次: %v", args)
	}
}

func countFlag(args []string, name string) int {
	count := 0
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			count++
		}
	}
	return count
}

func flagIndex(args []string, name string) int {
	for i, a := range args {
		if a == name {
			return i
		}
	}
	return -1
}

func TestParseResultCSV(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result.csv")
	content := "\ufeffIP 地址,已发送,已接收,丢包率,平均延迟,下载速度(MB/s),地区码\n172.66.204.3,4,4,0.00,49.29,1.50,HKG\n104.18.6.42,4,3,0.25,200.10,0.00,N/A\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	rows, err := parseResultCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("解析结果条数 = %d，期望 2", len(rows))
	}
	if rows[0].IP != "172.66.204.3" || rows[0].Country != "中国" || rows[0].Region != "香港" || rows[0].ColoName != "中国-香港" {
		t.Fatalf("第一行字段不正确: %+v", rows[0])
	}
	if rows[1].LossRate != 0.25 || rows[1].Country != "未知" || rows[1].Region != "" {
		t.Fatalf("第二行字段不正确: %+v", rows[1])
	}
}

func TestGitRemoteParsing(t *testing.T) {
	cases := []struct {
		raw        string
		host       string
		owner      string
		repo       string
		slug       string
		remote     bool
		expectMail string
	}{
		{
			"https://github.com/hushan099/WorkerVless2sub.git",
			"github.com", "hushan099", "WorkerVless2sub", "hushan099-WorkerVless2sub", true,
			"hushan099@users.noreply.github.com",
		},
		{
			"git@github.com:hushan099/WorkerVless2sub.git",
			"github.com", "hushan099", "WorkerVless2sub", "hushan099-WorkerVless2sub", true,
			"hushan099@users.noreply.github.com",
		},
		{
			"https://gitee.com/demo/cfst-list",
			"gitee.com", "demo", "cfst-list", "demo-cfst-list", true,
			"demo@localhost",
		},
		{
			"file:///C:/Users/test/remote.git",
			"", "test", "remote", "test-remote", true,
			"test@localhost",
		},
	}
	for _, c := range cases {
		host, owner, repo := parseGitRemote(c.raw)
		if host != c.host || owner != c.owner || repo != c.repo {
			t.Fatalf("parseGitRemote(%q) = %q,%q,%q，期望 %q,%q,%q", c.raw, host, owner, repo, c.host, c.owner, c.repo)
		}
		if slug := repoSlugFromURL(c.raw); slug != c.slug {
			t.Fatalf("repoSlugFromURL(%q) = %q，期望 %q", c.raw, slug, c.slug)
		}
		if got := isRemoteGitURL(c.raw); got != c.remote {
			t.Fatalf("isRemoteGitURL(%q) = %v，期望 %v", c.raw, got, c.remote)
		}
		_, email := defaultIdentityFromRemote(c.raw)
		if email != c.expectMail {
			t.Fatalf("defaultIdentityFromRemote(%q) email = %q，期望 %q", c.raw, email, c.expectMail)
		}
	}
	if isRemoteGitURL(`C:\Users\test\repo`) {
		t.Fatal("本地 Windows 路径不应被识别为远程地址")
	}
}
