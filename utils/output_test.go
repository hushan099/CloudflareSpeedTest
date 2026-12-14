package utils

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func withOutputConfig(t *testing.T, format, output, apiOutput string, apiPort int) {
	t.Helper()
	oldFormat, oldOutput, oldAPIOutput, oldAPIPort := Format, Output, APIOutput, APIPort
	Format, Output, APIOutput, APIPort = format, output, apiOutput, apiPort
	t.Cleanup(func() {
		Format, Output, APIOutput, APIPort = oldFormat, oldOutput, oldAPIOutput, oldAPIPort
	})
}

func TestExportCsvHasBOM(t *testing.T) {
	out := filepath.Join(t.TempDir(), "result.csv")
	withOutputConfig(t, FormatCSV, out, "", 443)

	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 1.5, "HKG"),
	}
	Export(data)

	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(content) < 3 || content[0] != 0xEF || content[1] != 0xBB || content[2] != 0xBF {
		t.Fatalf("result.csv 缺少 UTF-8 BOM")
	}
	if string(content[3:]) == "" {
		t.Fatalf("result.csv 内容为空")
	}
}

func TestExportAPI(t *testing.T) {
	out := filepath.Join(t.TempDir(), "addressesapi.txt")
	withOutputConfig(t, FormatAPI, out, "", 8443)

	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 1.5, "HKG"),
		newTestCFData("2606:4700::1", 4, 4, 20*time.Millisecond, 0, "LAX"),
		newTestCFData("1.1.1.3", 4, 4, 30*time.Millisecond, 0, ""),
	}
	Export(data)

	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "1.1.1.1:8443#中国-香港\n[2606:4700::1]:8443#美国-洛杉矶\n1.1.1.3:8443#未知\n"
	if string(content) != want {
		t.Fatalf("addressesapi 输出不正确:\n%s\n期望:\n%s", content, want)
	}
}

func TestExportJSON(t *testing.T) {
	out := filepath.Join(t.TempDir(), "result.json")
	withOutputConfig(t, FormatJSON, out, "", 443)

	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 12*time.Millisecond+346*time.Microsecond, 1.5*1024*1024, "HKG"),
	}
	Export(data)

	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var records []jsonRecord
	if err := json.Unmarshal(content, &records); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("JSON 记录数 = %d，期望 1", len(records))
	}
	r := records[0]
	if r.IP != "1.1.1.1" || r.LossRate != 0 || r.LatencyMS != 12.35 ||
		r.DownloadSpeedMBps != 1.5 || r.Colo != "HKG" || r.ColoName != "中国-香港" ||
		r.Country != "中国" || r.Region != "香港" {
		t.Fatalf("JSON 字段不正确: %+v", r)
	}
}

func TestExportIP(t *testing.T) {
	out := filepath.Join(t.TempDir(), "result.txt")
	withOutputConfig(t, FormatIP, out, "", 443)

	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 1, "HKG"),
		newTestCFData("2606:4700::1", 4, 4, 20*time.Millisecond, 0, "LAX"),
	}
	Export(data)

	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "1.1.1.1\n2606:4700::1\n" {
		t.Fatalf("IP 输出不正确: %q", content)
	}
}

func TestExportAdditionalAPI(t *testing.T) {
	dir := t.TempDir()
	csvOut := filepath.Join(dir, "result.csv")
	apiOut := filepath.Join(dir, "addressesapi.txt")
	withOutputConfig(t, FormatCSV, csvOut, apiOut, 2053)

	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 1.5, "HKG"),
		newTestCFData("1.1.1.2", 4, 4, 20*time.Millisecond, 0.5, "SJC"),
	}
	Export(data)

	if _, err := os.Stat(csvOut); err != nil {
		t.Fatalf("未生成 CSV: %v", err)
	}
	content, err := os.ReadFile(apiOut)
	if err != nil {
		t.Fatal(err)
	}
	want := "1.1.1.1:2053#中国-香港\n1.1.1.2:2053#美国-圣何塞\n"
	if string(content) != want {
		t.Fatalf("额外 addressesapi 输出不正确: %q", content)
	}
}

func TestLimitData(t *testing.T) {
	data := []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 5, "HKG"),
		newTestCFData("1.1.1.2", 4, 4, 20*time.Millisecond, 4, "HKG"),
		newTestCFData("1.1.1.3", 4, 4, 30*time.Millisecond, 3, "HKG"),
		newTestCFData("1.1.1.4", 4, 4, 40*time.Millisecond, 2, "LAX"),
		newTestCFData("1.1.1.5", 4, 4, 50*time.Millisecond, 1, "LAX"),
		newTestCFData("1.1.1.6", 4, 4, 60*time.Millisecond, 0, ""),
	}

	got := LimitData(data, 4, 0, 2)
	want := []string{"1.1.1.1", "1.1.1.2", "1.1.1.4", "1.1.1.5"}
	if len(got) != len(want) {
		t.Fatalf("LimitData() 条数 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i].IP.String() != want[i] {
			t.Fatalf("LimitData() 第 %d 条为 %s，期望 %s", i, got[i].IP, want[i])
		}
	}

	onePerColo := LimitData(data, 0, 0, 1)
	if len(onePerColo) != 3 {
		t.Fatalf("每个地区 1 条时应保留 3 条，实际 %d 条", len(onePerColo))
	}

	firstThree := LimitData(data, 3, 0, 0)
	if len(firstThree) != 3 || firstThree[2].IP.String() != "1.1.1.3" {
		t.Fatalf("总量限制结果不正确: %v", firstThree)
	}

	countryData := []CloudflareIPData{
		newTestCFData("2.2.2.1", 4, 4, 10*time.Millisecond, 5, "LAX"),
		newTestCFData("2.2.2.2", 4, 4, 20*time.Millisecond, 4, "SJC"),
		newTestCFData("2.2.2.3", 4, 4, 30*time.Millisecond, 3, "LAX"),
		newTestCFData("2.2.2.4", 4, 4, 40*time.Millisecond, 2, "HKG"),
	}
	onePerCountry := LimitData(countryData, 0, 1, 0)
	if len(onePerCountry) != 2 || onePerCountry[0].IP.String() != "2.2.2.1" ||
		onePerCountry[1].IP.String() != "2.2.2.4" {
		t.Fatalf("每个国家 1 条的结果不正确: %v", onePerCountry)
	}
}

func TestDefaultOutputNameAndNormalizeFormat(t *testing.T) {
	cases := map[string]string{
		"csv":     "result.csv",
		"JSON":    "result.json",
		"ip":      "result.txt",
		"api":     "addressesapi.txt",
		"unknown": "result.csv",
	}
	for format, want := range cases {
		if got := DefaultOutputName(format); got != want {
			t.Fatalf("DefaultOutputName(%q) = %q，期望 %q", format, got, want)
		}
	}
	if NormalizeFormat("TXT") != FormatIP {
		t.Fatalf("TXT 应规范为 ip 格式")
	}
	if !IsSupportedFormat("api") || IsSupportedFormat("unknown") {
		t.Fatalf("IsSupportedFormat 判断不正确")
	}
}

func TestColoName(t *testing.T) {
	cases := map[string]string{
		"HKG": "中国-香港",
		"hkg": "中国-香港",
		"US":  "美国",
		"ZZZ": "ZZZ",
		"":    "未知",
	}
	for colo, want := range cases {
		if got := ColoName(colo); got != want {
			t.Fatalf("ColoName(%q) = %q，期望 %q", colo, got, want)
		}
	}
}
