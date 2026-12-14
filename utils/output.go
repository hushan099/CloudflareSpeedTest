package utils

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
)

const (
	FormatCSV  = "csv"
	FormatJSON = "json"
	FormatIP   = "ip"
	FormatAPI  = "api"
)

var (
	// Format 主结果文件格式：csv(默认)、json、ip、api
	Format = FormatCSV
	// APIOutput 额外输出的 addressesapi 文件路径；为空表示不输出
	APIOutput = ""
	// APIPort addressesapi 格式使用的端口（即测速端口 -tp）
	APIPort = 443
	// MaxOutput 最终结果最多保留条数；0 不限制
	MaxOutput = 0
	// MaxPerCountry 每个国家最多保留条数；0 不限制
	MaxPerCountry = 0
	// MaxPerRegion 每个地区（国家-城市别名）最多保留条数；0 不限制
	MaxPerRegion = 0
)

// NormalizeFormat 将格式名规范化为小写；未知格式回退到 csv。
func NormalizeFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatJSON:
		return FormatJSON
	case FormatIP, "txt":
		return FormatIP
	case FormatAPI:
		return FormatAPI
	default:
		return FormatCSV
	}
}

// IsSupportedFormat 判断格式名是否被支持（不区分大小写）。
func IsSupportedFormat(format string) bool {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatCSV, FormatJSON, FormatIP, FormatAPI, "txt":
		return true
	}
	return false
}

// DefaultOutputName 返回未显式指定 -o 时各格式的默认文件名。
func DefaultOutputName(format string) string {
	switch NormalizeFormat(format) {
	case FormatJSON:
		return "result.json"
	case FormatIP:
		return "result.txt"
	case FormatAPI:
		return "addressesapi.txt"
	default:
		return "result.csv"
	}
}

func apiOutputEnabled() bool {
	return APIOutput != "" && APIOutput != " "
}

func newOutputFile(path string) *os.File {
	fp, err := os.Create(path)
	if err != nil {
		log.Fatalf("创建文件[%s]失败：%v", path, err)
	}
	return fp
}

// Export 按 -fmt 输出主结果文件，并在指定 -oapi 时额外输出 addressesapi 格式文件。
func Export(data []CloudflareIPData) {
	if len(data) == 0 {
		return
	}
	if !noOutput() {
		switch NormalizeFormat(Format) {
		case FormatJSON:
			exportJSON(data, Output)
		case FormatIP:
			exportIP(data, Output)
		case FormatAPI:
			exportAPI(data, Output)
		default:
			ExportCsv(data)
		}
	}
	if apiOutputEnabled() && APIOutput != Output {
		exportAPI(data, APIOutput)
	}
}

type jsonRecord struct {
	IP                string  `json:"ip"`
	Sended            int     `json:"sent"`
	Received          int     `json:"received"`
	LossRate          float64 `json:"loss_rate"`
	LatencyMS         float64 `json:"latency_ms"`
	DownloadSpeedMBps float64 `json:"download_speed_mbps"`
	Colo              string  `json:"colo"`
	ColoName          string  `json:"colo_name"`
	Country           string  `json:"country"`
	Region            string  `json:"region"`
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func exportJSON(data []CloudflareIPData, path string) {
	records := make([]jsonRecord, 0, len(data))
	for _, v := range data {
		colo := v.Colo
		if colo == "" {
			colo = "N/A"
		}
		country, region, _ := ColoParts(v.Colo)
		records = append(records, jsonRecord{
			IP:                v.IP.String(),
			Sended:            v.Sended,
			Received:          v.Received,
			LossRate:          round2(float64(v.getLossRate())),
			LatencyMS:         round2(v.Delay.Seconds() * 1000),
			DownloadSpeedMBps: round2(v.DownloadSpeed / 1024 / 1024),
			Colo:              colo,
			ColoName:          ColoName(v.Colo),
			Country:           country,
			Region:            region,
		})
	}
	content, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		log.Printf("序列化 JSON 失败：%v", err)
		return
	}
	fp := newOutputFile(path)
	defer fp.Close()
	if _, err := fp.Write(append(content, '\n')); err != nil {
		log.Printf("写入文件[%s]失败：%v", path, err)
	}
}

func exportIP(data []CloudflareIPData, path string) {
	fp := newOutputFile(path)
	defer fp.Close()
	for _, v := range data {
		if _, err := fmt.Fprintln(fp, v.IP.String()); err != nil {
			log.Printf("写入文件[%s]失败：%v", path, err)
			return
		}
	}
}

// exportAPI 输出 WorkerVless2sub 等可直接读取的格式：
// IP:端口#国家-城市
func exportAPI(data []CloudflareIPData, path string) {
	port := APIPort
	if port <= 0 {
		port = 443
	}
	fp := newOutputFile(path)
	defer fp.Close()
	for _, v := range data {
		ip := v.IP.String()
		if strings.Contains(ip, ":") {
			ip = "[" + ip + "]"
		}
		if _, err := fmt.Fprintf(fp, "%s:%d#%s\n", ip, port, ColoName(v.Colo)); err != nil {
			log.Printf("写入文件[%s]失败：%v", path, err)
			return
		}
	}
}

// LimitData 按总条数、每个国家条数和每个地区条数限制最终结果（保留传入顺序）。
func LimitData(data []CloudflareIPData, maxTotal, maxPerCountry, maxPerRegion int) []CloudflareIPData {
	if maxTotal <= 0 && maxPerCountry <= 0 && maxPerRegion <= 0 {
		return data
	}
	countryCount := make(map[string]int)
	regionCount := make(map[string]int)
	result := make([]CloudflareIPData, 0, len(data))
	for _, v := range data {
		if maxTotal > 0 && len(result) >= maxTotal {
			break
		}
		country, _, alias := ColoParts(v.Colo)
		if maxPerCountry > 0 && countryCount[country] >= maxPerCountry {
			continue
		}
		if maxPerRegion > 0 && regionCount[alias] >= maxPerRegion {
			continue
		}
		countryCount[country]++
		regionCount[alias]++
		result = append(result, v)
	}
	return result
}
