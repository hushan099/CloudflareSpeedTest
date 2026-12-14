package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/XIU2/CloudflareSpeedTest/task"
	"github.com/XIU2/CloudflareSpeedTest/utils"
)

var (
	version, versionNew string
)

// 测速后按国家/地区过滤的列表（由 -country / -region 解析而来）
var countryFilterList, regionFilterList []string

func init() {
	var printVersion bool
	var help = `
CloudflareSpeedTest ` + version + `
测试各个 CDN 或网站所有 IP 的延迟和速度，获取最快 IP (IPv4+IPv6)！
https://github.com/XIU2/CloudflareSpeedTest

参数：
    -n 200
        延迟测速线程；越多延迟测速越快，性能弱的设备 (如路由器) 请勿太高；(默认 200 最多 1000)
    -t 4
        延迟测速次数；单个 IP 延迟测速的次数；(默认 4 次)
    -dn 10
        下载测速数量；延迟测速并排序后，从最低延迟起下载测速的数量；(默认 10 个)
    -dt 10
        下载测速时间；单个 IP 下载测速最长时间，不能太短；(默认 10 秒)
    -tp 443
        指定测速端口；延迟测速/下载测速时使用的端口；(默认 443 端口)
    -url https://cf.xiu2.xyz/url
        指定测速地址；延迟测速(HTTPing)/下载测速时使用的地址，默认地址不保证可用性，建议自建；

    -httping
        切换测速模式；延迟测速模式改为 HTTP 协议，所用测试地址为 [-url] 参数；(默认 TCPing)
    -httping-code 200
        有效状态代码；HTTPing 延迟测速时网页返回的有效 HTTP 状态码，仅限一个；(默认 200 301 302)
    -cfcolo HKG,KHH,NRT,LAX,SEA,SJC,FRA,MAD
        匹配指定地区；IATA 机场地区码或国家/城市码，英文逗号分隔，仅 HTTPing 模式可用；(默认 所有地区)

    -tl 200
        平均延迟上限；只输出低于指定平均延迟的 IP，各上下限条件可搭配使用；(默认 9999 ms)
    -tll 40
        平均延迟下限；只输出高于指定平均延迟的 IP；(默认 0 ms)
    -tlr 0.2
        丢包几率上限；只输出低于/等于指定丢包率的 IP，范围 0.00~1.00，0 过滤掉任何丢包的 IP；(默认 1.00)
    -sl 5
        下载速度下限；只输出高于指定下载速度的 IP，凑够指定数量 [-dn] 才会停止测速；(默认 0.00 MB/s)

    -p 10
        显示结果数量；测速后直接显示指定数量的结果，为 0 时不显示结果直接退出；(默认 10 个)
    -f ip.txt
        IP段数据文件；如路径含有空格请加上引号；支持其他 CDN IP段；(默认 ip.txt)
    -ip 1.1.1.1,2.2.2.2/24,2606:4700::/32
        指定IP段数据；直接通过参数指定要测速的 IP 段数据，英文逗号分隔；(默认 空)
    -o result.csv
        写入结果文件；如路径含有空格请加上引号；值为空时不写入文件 [-o ""]；(默认 result.csv)
        未显式指定 -o 时，默认文件名会随 -fmt 变化
    -fmt csv
        结果文件格式：csv / json / ip / api；(默认 csv)
        api 格式每行输出：IP:端口#国家-城市（可直接用于 WorkerVless2sub 的 addressesapi.txt）
    -oapi addressesapi.txt
        额外输出 addressesapi 格式文件；端口使用 -tp 指定值；(默认 不输出)
        例：-o result.csv -oapi addressesapi.txt 可一次同时生成两种文件
    -max 0
        最终结果最多保留 N 条；0 不限制；(默认 0)
    -rmax 0
        每个地区（国家-城市别名）最多保留 N 条；0 不限制；(默认 0)
    -cmax 0
        每个国家最多保留 N 条；0 不限制；(默认 0)
    -country 美国,日本
        只保留指定国家的 IP，英文逗号分隔；支持中文国家名或国家代码（如 US、JP）；(默认 全部国家)
    -region 香港,洛杉矶
        只保留指定地区的 IP，英文逗号分隔；支持中文地区名或地区码（如 HKG、LAX）；(默认 全部地区)
        注意：-country / -region 是测速后的输出过滤；TCPing 模式下未下载测速的 IP 地区码为空，会被过滤掉
        如需在 HTTPing 测速阶段就按地区码过滤，仍可使用 -cfcolo 参数

    -dd
        禁用下载测速；禁用后测速结果会按延迟排序 (默认按下载速度排序)；(默认 启用)
    -allip
        测速全部的IP；对 IP 段中的每个 IP (仅支持 IPv4) 进行测速；(默认 每个 /24 段随机测速一个 IP)

    -debug
        调试输出模式；会在一些非预期情况下输出更多日志以便判断原因；(默认 关闭)

    -v
        打印程序版本 + 检查版本更新
    -h
        打印帮助说明
`
	var minDelay, maxDelay, downloadTime int
	var maxLossRate float64
	var countryFilter, regionFilter string
	flag.IntVar(&task.Routines, "n", 200, "延迟测速线程")
	flag.IntVar(&task.PingTimes, "t", 4, "延迟测速次数")
	flag.IntVar(&task.TestCount, "dn", 10, "下载测速数量")
	flag.IntVar(&downloadTime, "dt", 10, "下载测速时间")
	flag.IntVar(&task.TCPPort, "tp", 443, "指定测速端口")
	flag.StringVar(&task.URL, "url", "https://cf.xiu2.xyz/url", "指定测速地址")

	flag.BoolVar(&task.Httping, "httping", false, "切换测速模式")
	flag.IntVar(&task.HttpingStatusCode, "httping-code", 0, "有效状态代码")
	flag.StringVar(&task.HttpingCFColo, "cfcolo", "", "匹配指定地区")

	flag.IntVar(&maxDelay, "tl", 9999, "平均延迟上限")
	flag.IntVar(&minDelay, "tll", 0, "平均延迟下限")
	flag.Float64Var(&maxLossRate, "tlr", 1, "丢包几率上限")
	flag.Float64Var(&task.MinSpeed, "sl", 0, "下载速度下限")

	flag.IntVar(&utils.PrintNum, "p", 10, "显示结果数量")
	flag.StringVar(&task.IPFile, "f", "ip.txt", "IP段数据文件")
	flag.StringVar(&task.IPText, "ip", "", "指定IP段数据")
	flag.StringVar(&utils.Output, "o", "result.csv", "输出结果文件")
	flag.StringVar(&utils.Format, "fmt", "csv", "结果文件格式（csv/json/ip/api）")
	flag.StringVar(&utils.APIOutput, "oapi", "", "额外输出 addressesapi 格式文件")
	flag.IntVar(&utils.MaxOutput, "max", 0, "最终结果最多保留条数")
	flag.IntVar(&utils.MaxPerRegion, "rmax", 0, "每个地区最多保留条数")
	flag.IntVar(&utils.MaxPerCountry, "cmax", 0, "每个国家最多保留条数")
	flag.StringVar(&countryFilter, "country", "", "只保留指定国家（中文名或国家代码，英文逗号分隔）")
	flag.StringVar(&regionFilter, "region", "", "只保留指定地区（中文地区名或地区码，英文逗号分隔）")

	flag.BoolVar(&task.Disable, "dd", false, "禁用下载测速")
	flag.BoolVar(&task.TestAll, "allip", false, "测速全部 IP")

	flag.BoolVar(&utils.Debug, "debug", false, "调试输出模式")

	flag.BoolVar(&printVersion, "v", false, "打印程序版本")
	flag.Usage = func() { fmt.Print(help) }
	flag.Parse()

	outputExplicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "o" {
			outputExplicit = true
		}
	})
	if !utils.IsSupportedFormat(utils.Format) {
		utils.Yellow.Printf("[提示] 未知的结果文件格式 [%s]，已回退为 csv\n", utils.Format)
	}
	utils.Format = utils.NormalizeFormat(utils.Format)
	if !outputExplicit {
		utils.Output = utils.DefaultOutputName(utils.Format)
	}
	countryFilterList = utils.ParseList(countryFilter)
	regionFilterList = utils.ParseList(regionFilter)

	if task.MinSpeed > 0 && time.Duration(maxDelay)*time.Millisecond == utils.InputMaxDelay {
		utils.Yellow.Println("[提示] 在使用 [-sl] 参数时，建议搭配 [-tl] 参数，以避免因凑不够 [-dn] 数量而一直测速...")
	}
	utils.InputMaxDelay = time.Duration(maxDelay) * time.Millisecond
	utils.InputMinDelay = time.Duration(minDelay) * time.Millisecond
	utils.InputMaxLossRate = float32(maxLossRate)
	task.Timeout = time.Duration(downloadTime) * time.Second
	task.HttpingCFColomap = task.MapColoMap()

	if printVersion {
		println(version)
		fmt.Println("检查版本更新中...")
		checkUpdate()
		if versionNew != "" {
			utils.Yellow.Printf("*** 发现新版本 [%s]！请前往 [https://github.com/XIU2/CloudflareSpeedTest] 更新！ ***", versionNew)
		} else {
			utils.Green.Println("当前为最新版本 [" + version + "]！")
		}
		os.Exit(0)
	}
}

func main() {
	task.InitRandSeed() // 置随机数种子

	fmt.Printf("# XIU2/CloudflareSpeedTest %s \n\n", version)

	// 开始延迟测速 + 过滤延迟/丢包
	pingData := task.NewPing().Run().FilterDelay().FilterLossRate()
	// 开始下载测速
	speedData := task.TestDownloadSpeed(pingData)
	utils.APIPort = task.TCPPort
	speedData = utils.FilterData(speedData, countryFilterList, regionFilterList)
	speedData = utils.LimitData(speedData, utils.MaxOutput, utils.MaxPerCountry, utils.MaxPerRegion)
	utils.Export(speedData) // 输出文件（csv/json/ip/api，可额外输出 addressesapi）
	speedData.Print()       // 打印结果
	endPrint()              // 根据情况选择退出方式（针对 Windows）
}

// 根据情况选择退出方式（针对 Windows）
func endPrint() {
	if utils.NoPrintResult() { // 如果不需要打印测速结果，则直接退出
		return
	}
	if runtime.GOOS == "windows" { // 如果是 Windows 系统，则需要按下 回车键 或 Ctrl+C 退出（避免通过双击运行时，测速完毕后直接关闭）
		fmt.Printf("按下 回车键 或 Ctrl+C 退出。")
		fmt.Scanln()
	}
}

// 检查更新
func checkUpdate() {
	timeout := 10 * time.Second
	client := http.Client{Timeout: timeout}
	res, err := client.Get("https://api.xiu2.xyz/ver/cloudflarespeedtest.txt")
	if err != nil {
		return
	}
	// 读取资源数据 body: []byte
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return
	}
	// 关闭资源流
	defer res.Body.Close()
	remoteVersion := strings.TrimSpace(string(body))
	baseVersion := version
	if i := strings.IndexByte(baseVersion, '+'); i >= 0 {
		baseVersion = baseVersion[:i]
	}
	if remoteVersion != baseVersion {
		versionNew = remoteVersion
	}
}
