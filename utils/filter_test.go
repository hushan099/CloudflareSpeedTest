package utils

import (
	"testing"
	"time"
)

func testIPsForFilter() []CloudflareIPData {
	return []CloudflareIPData{
		newTestCFData("1.1.1.1", 4, 4, 10*time.Millisecond, 5, "LAX"),
		newTestCFData("1.1.1.2", 4, 4, 20*time.Millisecond, 4, "SJC"),
		newTestCFData("1.1.1.3", 4, 4, 30*time.Millisecond, 3, "HKG"),
		newTestCFData("1.1.1.4", 4, 4, 40*time.Millisecond, 2, "NRT"),
		newTestCFData("1.1.1.5", 4, 4, 50*time.Millisecond, 1, "HND"),
		newTestCFData("1.1.1.6", 4, 4, 60*time.Millisecond, 0, "FRA"),
		newTestCFData("1.1.1.7", 4, 4, 70*time.Millisecond, 0, ""),
	}
}

func ipList(data []CloudflareIPData) []string {
	ips := make([]string, 0, len(data))
	for _, v := range data {
		ips = append(ips, v.IP.String())
	}
	return ips
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestParseList(t *testing.T) {
	got := ParseList(" 美国， 日本;US, us, ")
	want := []string{"美国", "日本", "US"}
	if !equalStrings(got, want) {
		t.Fatalf("ParseList() = %v，期望 %v", got, want)
	}
	if len(ParseList("  ， ; ")) != 0 {
		t.Fatalf("空列表应返回 nil 或空切片")
	}
}

func TestColoParts(t *testing.T) {
	country, region, alias := ColoParts("HKG")
	if country != "中国" || region != "香港" || alias != "中国-香港" {
		t.Fatalf("ColoParts(HKG) = %q, %q, %q", country, region, alias)
	}
	country, region, alias = ColoParts("US")
	if country != "美国" || region != "" || alias != "美国" {
		t.Fatalf("ColoParts(US) = %q, %q, %q", country, region, alias)
	}
	country, region, alias = ColoParts("")
	if country != "未知" || region != "" || alias != "未知" {
		t.Fatalf("ColoParts(空) = %q, %q, %q", country, region, alias)
	}
}

func TestFilterDataCountry(t *testing.T) {
	data := testIPsForFilter()

	cases := []struct {
		name      string
		countries []string
		want      []string
	}{
		{"中文国家名", []string{"美国"}, []string{"1.1.1.1", "1.1.1.2"}},
		{"国家代码", []string{"US"}, []string{"1.1.1.1", "1.1.1.2"}},
		{"多个国家", []string{"中国", "日本"}, []string{"1.1.1.3", "1.1.1.4", "1.1.1.5"}},
		{"中国代码", []string{"CN"}, []string{"1.1.1.3"}},
		{"未匹配", []string{"德国", "LAX"}, []string{"1.1.1.6"}},
	}
	for _, c := range cases {
		got := FilterData(data, c.countries, nil)
		if !equalStrings(ipList(got), c.want) {
			t.Fatalf("%s: FilterData() = %v，期望 %v", c.name, ipList(got), c.want)
		}
	}
}

func TestFilterDataRegion(t *testing.T) {
	data := testIPsForFilter()

	cases := []struct {
		name    string
		regions []string
		want    []string
	}{
		{"中文地区名", []string{"香港"}, []string{"1.1.1.3"}},
		{"地区码", []string{"HKG"}, []string{"1.1.1.3"}},
		{"同一城市多个地区码", []string{"东京"}, []string{"1.1.1.4", "1.1.1.5"}},
		{"完整别名", []string{"中国-香港"}, []string{"1.1.1.3"}},
		{"多个地区码", []string{"LAX", "NRT"}, []string{"1.1.1.1", "1.1.1.4"}},
	}
	for _, c := range cases {
		got := FilterData(data, nil, c.regions)
		if !equalStrings(ipList(got), c.want) {
			t.Fatalf("%s: FilterData() = %v，期望 %v", c.name, ipList(got), c.want)
		}
	}
}

func TestFilterDataCountryAndRegion(t *testing.T) {
	data := testIPsForFilter()

	got := FilterData(data, []string{"日本"}, []string{"东京"})
	if !equalStrings(ipList(got), []string{"1.1.1.4", "1.1.1.5"}) {
		t.Fatalf("国家与地区组合过滤结果不正确: %v", ipList(got))
	}

	got = FilterData(data, []string{"美国"}, []string{"东京"})
	if len(got) != 0 {
		t.Fatalf("国家与地区不匹配时应为空，实际: %v", ipList(got))
	}

	got = FilterData(data, []string{"美国"}, nil)
	if len(got) != 2 {
		t.Fatalf("仅按国家过滤应保留 2 个，实际 %d", len(got))
	}

	if len(FilterData(data, nil, nil)) != len(data) {
		t.Fatalf("未设置过滤条件时应原样返回")
	}
}

func TestColoChoices(t *testing.T) {
	countries, regions := ColoChoices()
	has := func(list []string, target string) bool {
		for _, v := range list {
			if v == target {
				return true
			}
		}
		return false
	}
	if !has(countries, "美国") || !has(countries, "中国") {
		t.Fatalf("国家列表缺少预期值: %v", countries)
	}
	if !has(regions, "香港") || !has(regions, "洛杉矶") {
		t.Fatalf("地区列表缺少预期值: %v", regions)
	}
	for i := 1; i < len(countries); i++ {
		if countries[i] < countries[i-1] {
			t.Fatalf("国家列表未排序")
		}
	}
}
