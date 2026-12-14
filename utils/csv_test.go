package utils

import (
	"net"
	"sort"
	"testing"
	"time"
)

func newTestCFData(ip string, sent, received int, delay time.Duration, speed float64, colo string) CloudflareIPData {
	return CloudflareIPData{
		PingData: &PingData{
			IP:       &net.IPAddr{IP: net.ParseIP(ip)},
			Sended:   sent,
			Received: received,
			Delay:    delay,
			Colo:     colo,
		},
		DownloadSpeed: speed,
	}
}

func TestFilterDelayAcrossLossRateGroups(t *testing.T) {
	oldMax, oldMin := InputMaxDelay, InputMinDelay
	defer func() {
		InputMaxDelay, InputMinDelay = oldMax, oldMin
	}()
	InputMaxDelay = 200 * time.Millisecond
	InputMinDelay = 0

	// 延迟测速结果按“丢包率优先、同丢包率内按延迟”排序
	data := PingDelaySet{
		newTestCFData("1.1.1.1", 4, 4, 100*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.2", 4, 4, 500*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.3", 4, 3, 50*time.Millisecond, 0, ""),
	}

	got := data.FilterDelay()
	if len(got) != 2 {
		t.Fatalf("FilterDelay() 保留了 %d 个 IP，期望 2 个", len(got))
	}
	if got[0].IP.String() != "1.1.1.1" || got[1].IP.String() != "1.1.1.3" {
		t.Fatalf("FilterDelay() 结果不正确：%s, %s", got[0].IP, got[1].IP)
	}
}

func TestFilterDelayMinDelay(t *testing.T) {
	oldMax, oldMin := InputMaxDelay, InputMinDelay
	defer func() {
		InputMaxDelay, InputMinDelay = oldMax, oldMin
	}()
	InputMaxDelay = 200 * time.Millisecond
	InputMinDelay = 60 * time.Millisecond

	data := PingDelaySet{
		newTestCFData("1.1.1.1", 4, 4, 40*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.2", 4, 4, 80*time.Millisecond, 0, ""),
	}

	got := data.FilterDelay()
	if len(got) != 1 || got[0].IP.String() != "1.1.1.2" {
		t.Fatalf("FilterDelay() 延迟下限过滤结果不正确：%v", got)
	}
}

func TestDownloadSpeedSortTieBreak(t *testing.T) {
	data := DownloadSpeedSet{
		newTestCFData("1.1.1.3", 4, 3, 30*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.2", 4, 4, 80*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.1", 4, 4, 20*time.Millisecond, 0, ""),
		newTestCFData("1.1.1.4", 4, 4, 10*time.Millisecond, 2, ""),
	}
	sort.Sort(data)

	want := []string{"1.1.1.4", "1.1.1.1", "1.1.1.2", "1.1.1.3"}
	for i, ip := range want {
		if data[i].IP.String() != ip {
			t.Fatalf("排序结果第 %d 个为 %s，期望 %s", i, data[i].IP, ip)
		}
	}
}
