package utils

import "strings"

// ParseList 解析英文/中文逗号或分号分隔的列表，去除空白并去重（不区分大小写）。
func ParseList(value string) []string {
	replacer := strings.NewReplacer("，", ",", "；", ",", ";", ",")
	value = replacer.Replace(value)
	if strings.TrimSpace(value) == "" {
		return nil
	}
	seen := make(map[string]bool)
	result := make([]string, 0)
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

func matchCountry(colo string, countries []string) bool {
	country, _, _ := ColoParts(colo)
	for _, wanted := range countries {
		if strings.EqualFold(wanted, country) {
			return true
		}
		for _, code := range countryCodes[country] {
			if strings.EqualFold(wanted, code) {
				return true
			}
		}
	}
	return false
}

func matchRegion(colo string, regions []string) bool {
	_, region, alias := ColoParts(colo)
	code := strings.ToUpper(strings.TrimSpace(colo))
	for _, wanted := range regions {
		if strings.EqualFold(wanted, code) || strings.EqualFold(wanted, alias) {
			return true
		}
		if region != "" && strings.EqualFold(wanted, region) {
			return true
		}
	}
	return false
}

// FilterData 测速后按国家、地区过滤结果：
// 同一维度多个值时是“或”关系，国家与地区之间是“且”关系。
func FilterData(data []CloudflareIPData, countries, regions []string) []CloudflareIPData {
	if len(countries) == 0 && len(regions) == 0 {
		return data
	}
	result := make([]CloudflareIPData, 0, len(data))
	for _, v := range data {
		if len(countries) > 0 && !matchCountry(v.Colo, countries) {
			continue
		}
		if len(regions) > 0 && !matchRegion(v.Colo, regions) {
			continue
		}
		result = append(result, v)
	}
	return result
}
