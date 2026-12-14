package utils

import (
	"sort"
	"strings"
)

// coloNames 将 CDN 返回的地区码（IATA 三字码或二字国家/区域码）映射为中文“国家-城市”别名。
// 未收录的地区码由 ColoName 原样返回。
var coloNames = map[string]string{
	"ACC": "加纳-阿克拉",
	"ADD": "埃塞俄比亚-亚的斯亚贝巴",
	"ADL": "澳大利亚-阿德莱德",
	"AE":  "阿联酋",
	"AKL": "新西兰-奥克兰",
	"AM":  "亚美尼亚",
	"AMM": "约旦-安曼",
	"AMS": "荷兰-阿姆斯特丹",
	"AR":  "阿根廷",
	"ARN": "瑞典-斯德哥尔摩",
	"AT":  "奥地利",
	"ATH": "希腊-雅典",
	"ATL": "美国-亚特兰大",
	"AU":  "澳大利亚",
	"AUH": "阿联酋-阿布扎比",
	"AZ":  "阿塞拜疆",
	"BAH": "巴林-麦纳麦",
	"BAK": "阿塞拜疆-巴库",
	"BCN": "西班牙-巴塞罗那",
	"BD":  "孟加拉国",
	"BE":  "比利时",
	"BEG": "塞尔维亚-贝尔格莱德",
	"BER": "德国-柏林",
	"BEY": "黎巴嫩-贝鲁特",
	"BG":  "保加利亚",
	"BH":  "巴林",
	"BKK": "泰国-曼谷",
	"BLR": "印度-班加罗尔",
	"BNE": "澳大利亚-布里斯班",
	"BOG": "哥伦比亚-波哥大",
	"BOM": "印度-孟买",
	"BOS": "美国-波士顿",
	"BR":  "巴西",
	"BRU": "比利时-布鲁塞尔",
	"BUD": "匈牙利-布达佩斯",
	"BUH": "罗马尼亚-布加勒斯特",
	"BY":  "白俄罗斯",
	"CA":  "加拿大",
	"CAI": "埃及-开罗",
	"CCU": "印度-加尔各答",
	"CDG": "法国-巴黎",
	"CEB": "菲律宾-宿务",
	"CGK": "印度尼西亚-雅加达",
	"CH":  "瑞士",
	"CHC": "新西兰-基督城",
	"CL":  "智利",
	"CLT": "美国-夏洛特",
	"CMB": "斯里兰卡-科伦坡",
	"CMN": "摩洛哥-卡萨布兰卡",
	"CN":  "中国",
	"CNX": "泰国-清迈",
	"CO":  "哥伦比亚",
	"CPH": "丹麦-哥本哈根",
	"CPT": "南非-开普敦",
	"CZ":  "捷克",
	"DAC": "孟加拉国-达卡",
	"DCA": "美国-华盛顿",
	"DE":  "德国",
	"DEL": "印度-新德里",
	"DEN": "美国-丹佛",
	"DFW": "美国-达拉斯",
	"DK":  "丹麦",
	"DME": "俄罗斯-莫斯科",
	"DOH": "卡塔尔-多哈",
	"DPS": "印度尼西亚-巴厘岛",
	"DTW": "美国-底特律",
	"DUB": "爱尔兰-都柏林",
	"DUS": "德国-杜塞尔多夫",
	"DXB": "阿联酋-迪拜",
	"EC":  "厄瓜多尔",
	"EDI": "英国-爱丁堡",
	"EE":  "爱沙尼亚",
	"EG":  "埃及",
	"ES":  "西班牙",
	"ET":  "埃塞俄比亚",
	"EVN": "亚美尼亚-埃里温",
	"EWR": "美国-纽约",
	"EZE": "阿根廷-布宜诺斯艾利斯",
	"FCO": "意大利-罗马",
	"FI":  "芬兰",
	"FJ":  "斐济",
	"FR":  "法国",
	"FRA": "德国-法兰克福",
	"FUK": "日本-福冈",
	"GB":  "英国",
	"GE":  "格鲁吉亚",
	"GH":  "加纳",
	"GIG": "巴西-里约热内卢",
	"GR":  "希腊",
	"GRU": "巴西-圣保罗",
	"GVA": "瑞士-日内瓦",
	"GYD": "阿塞拜疆-巴库",
	"HAM": "德国-汉堡",
	"HAN": "越南-河内",
	"HEL": "芬兰-赫尔辛基",
	"HK":  "中国-香港",
	"HKG": "中国-香港",
	"HND": "日本-东京",
	"HNL": "美国-檀香山",
	"HR":  "克罗地亚",
	"HU":  "匈牙利",
	"HYD": "印度-海得拉巴",
	"IAD": "美国-华盛顿",
	"IAH": "美国-休斯敦",
	"ICN": "韩国-首尔",
	"ID":  "印度尼西亚",
	"IEV": "乌克兰-基辅",
	"IL":  "以色列",
	"IN":  "印度",
	"ISB": "巴基斯坦-伊斯兰堡",
	"IST": "土耳其-伊斯坦布尔",
	"IT":  "意大利",
	"JED": "沙特阿拉伯-吉达",
	"JFK": "美国-纽约",
	"JHB": "马来西亚-新山",
	"JNB": "南非-约翰内斯堡",
	"JO":  "约旦",
	"JP":  "日本",
	"KBP": "乌克兰-基辅",
	"KE":  "肯尼亚",
	"KH":  "柬埔寨",
	"KHH": "中国-高雄",
	"KHI": "巴基斯坦-卡拉奇",
	"KIX": "日本-大阪",
	"KR":  "韩国",
	"KTM": "尼泊尔-加德满都",
	"KUL": "马来西亚-吉隆坡",
	"KW":  "科威特",
	"KWI": "科威特-科威特城",
	"LA":  "老挝",
	"LAS": "美国-拉斯维加斯",
	"LAX": "美国-洛杉矶",
	"LB":  "黎巴嫩",
	"LED": "俄罗斯-圣彼得堡",
	"LHR": "英国-伦敦",
	"LIM": "秘鲁-利马",
	"LIS": "葡萄牙-里斯本",
	"LK":  "斯里兰卡",
	"LOS": "尼日利亚-拉各斯",
	"LT":  "立陶宛",
	"LV":  "拉脱维亚",
	"LYS": "法国-里昂",
	"MA":  "摩洛哥",
	"MAA": "印度-金奈",
	"MAD": "西班牙-马德里",
	"MAN": "英国-曼彻斯特",
	"MCT": "阿曼-马斯喀特",
	"MEL": "澳大利亚-墨尔本",
	"MEX": "墨西哥-墨西哥城",
	"MFM": "中国-澳门",
	"MIA": "美国-迈阿密",
	"MLA": "马耳他-瓦莱塔",
	"MM":  "缅甸",
	"MNL": "菲律宾-马尼拉",
	"MO":  "中国-澳门",
	"MRS": "法国-马赛",
	"MSP": "美国-明尼阿波利斯",
	"MSQ": "白俄罗斯-明斯克",
	"MT":  "马耳他",
	"MUC": "德国-慕尼黑",
	"MX":  "墨西哥",
	"MXP": "意大利-米兰",
	"MY":  "马来西亚",
	"NAN": "斐济-楠迪",
	"NBO": "肯尼亚-内罗毕",
	"NG":  "尼日利亚",
	"NL":  "荷兰",
	"NO":  "挪威",
	"NP":  "尼泊尔",
	"NRT": "日本-东京",
	"NZ":  "新西兰",
	"OKA": "日本-冲绳",
	"OM":  "阿曼",
	"OPO": "葡萄牙-波尔图",
	"ORD": "美国-芝加哥",
	"OSL": "挪威-奥斯陆",
	"PA":  "巴拿马",
	"PDX": "美国-波特兰",
	"PE":  "秘鲁",
	"PER": "澳大利亚-珀斯",
	"PH":  "菲律宾",
	"PHX": "美国-凤凰城",
	"PK":  "巴基斯坦",
	"PL":  "波兰",
	"PNH": "柬埔寨-金边",
	"PRG": "捷克-布拉格",
	"PT":  "葡萄牙",
	"PTY": "巴拿马-巴拿马城",
	"PUS": "韩国-釜山",
	"QA":  "卡塔尔",
	"RGN": "缅甸-仰光",
	"RIX": "拉脱维亚-里加",
	"RO":  "罗马尼亚",
	"RS":  "塞尔维亚",
	"RU":  "俄罗斯",
	"RUH": "沙特阿拉伯-利雅得",
	"SA":  "沙特阿拉伯",
	"SCL": "智利-圣地亚哥",
	"SE":  "瑞典",
	"SEA": "美国-西雅图",
	"SFO": "美国-旧金山",
	"SG":  "新加坡",
	"SGN": "越南-胡志明市",
	"SIN": "新加坡",
	"SJC": "美国-圣何塞",
	"SLC": "美国-盐湖城",
	"SOF": "保加利亚-索非亚",
	"STR": "德国-斯图加特",
	"SVO": "俄罗斯-莫斯科",
	"SYD": "澳大利亚-悉尼",
	"TBS": "格鲁吉亚-第比利斯",
	"TH":  "泰国",
	"TLL": "爱沙尼亚-塔林",
	"TLV": "以色列-特拉维夫",
	"TPE": "中国-台北",
	"TR":  "土耳其",
	"TW":  "中国-台北",
	"UA":  "乌克兰",
	"UIO": "厄瓜多尔-基多",
	"UK":  "英国",
	"US":  "美国",
	"VIE": "奥地利-维也纳",
	"VN":  "越南",
	"VNO": "立陶宛-维尔纽斯",
	"VTE": "老挝-万象",
	"WAW": "波兰-华沙",
	"YUL": "加拿大-蒙特利尔",
	"YVR": "加拿大-温哥华",
	"YYC": "加拿大-卡尔加里",
	"YYZ": "加拿大-多伦多",
	"ZA":  "南非",
	"ZAG": "克罗地亚-萨格勒布",
	"ZRH": "瑞士-苏黎世",
}

// ColoName 返回地区码对应的中文别名；空值返回“未知”，未收录的地区码原样返回。
func ColoName(colo string) string {
	code := strings.ToUpper(strings.TrimSpace(colo))
	if code == "" {
		return "未知"
	}
	if name, ok := coloNames[code]; ok {
		return name
	}
	return code
}

// countryCodes 保存“国家名 -> 二字国家代码”的映射，例如 美国 -> [US]。
// 仅使用值为纯国家名的二字码条目，带“-”的条目（如 HK -> 中国-香港）视为地区。
var countryCodes = map[string][]string{}

func init() {
	for code, name := range coloNames {
		if len(code) != 2 || strings.Contains(name, "-") {
			continue
		}
		countryCodes[name] = append(countryCodes[name], code)
	}
}

// ColoParts 把地区码拆分为国家、地区（城市）和完整别名。
// 例如 HKG -> 中国 / 香港 / 中国-香港；US -> 美国 / "" / 美国。
func ColoParts(colo string) (country, region, alias string) {
	alias = ColoName(colo)
	if i := strings.Index(alias, "-"); i >= 0 {
		return alias[:i], alias[i+1:], alias
	}
	return alias, "", alias
}

// ColoCountry 返回地区码对应的国家名。
func ColoCountry(colo string) string {
	country, _, _ := ColoParts(colo)
	return country
}

// ColoRegion 返回地区码对应的地区（城市）名。
func ColoRegion(colo string) string {
	_, region, _ := ColoParts(colo)
	return region
}

// ColoChoices 返回映射表中出现过的国家名和地区（城市）名，去重并排序，供面板等前端选择使用。
func ColoChoices() (countries, regions []string) {
	countrySet := make(map[string]bool)
	regionSet := make(map[string]bool)
	for code := range coloNames {
		country, region, _ := ColoParts(code)
		if country != "" && country != "未知" {
			countrySet[country] = true
		}
		if region != "" {
			regionSet[region] = true
		}
	}
	for name := range countrySet {
		countries = append(countries, name)
	}
	for name := range regionSet {
		regions = append(regions, name)
	}
	sort.Strings(countries)
	sort.Strings(regions)
	return
}
