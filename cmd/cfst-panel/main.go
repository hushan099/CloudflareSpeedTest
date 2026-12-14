package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

//go:embed assets
var assetsFS embed.FS

var panelVersion = "1.0.0"

func main() {
	var listen string
	var noOpen bool
	var noExit bool
	var dir string
	flag.StringVar(&listen, "listen", "127.0.0.1:8787", "面板监听地址")
	flag.BoolVar(&noOpen, "no-open", false, "启动后不自动打开浏览器")
	flag.BoolVar(&noExit, "no-exit", false, "不随浏览器页面关闭自动退出")
	flag.StringVar(&dir, "dir", "", "工作目录（默认与面板程序相同目录）")
	flag.Parse()

	workDir := dir
	if workDir == "" {
		if exe, err := os.Executable(); err == nil {
			workDir = filepath.Dir(exe)
		} else {
			workDir, _ = os.Getwd()
		}
	}
	workDir, err := filepath.Abs(workDir)
	if err != nil {
		fatal("工作目录无效: %v", err)
	}

	app, err := NewApp(workDir)
	if err != nil {
		fatal("初始化面板失败: %v", err)
	}
	app.noExit = noExit

	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		fatal("读取内嵌资源失败: %v", err)
	}

	ln, actualAddr, err := listenFirstAvailable(listen)
	if err != nil {
		fatal("监听端口失败: %v", err)
	}
	url := "http://" + actualAddr + "/"

	fmt.Println("==========================================")
	fmt.Printf("  CFST 面板 v%s 已启动\n", panelVersion)
	fmt.Printf("  浏览器地址: %s\n", url)
	fmt.Printf("  工作目录:   %s\n", workDir)
	fmt.Println("  保持此窗口打开；按 Ctrl+C 可停止面板。")
	fmt.Println("==========================================")

	if !noOpen {
		go func() {
			if err := openBrowser(url); err != nil {
				showMessage("无法自动打开浏览器", "请手动打开地址：\n"+url+"\n\n错误："+err.Error())
			}
		}()
	}

	srv := &http.Server{
		Handler:           app.routes(sub),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt)
		<-ch
		app.Shutdown()
		_ = srv.Close()
	}()

	go func() {
		<-app.Quit()
		app.Shutdown()
		_ = srv.Close()
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fatal("HTTP 服务异常: %v", err)
	}
}

func fatal(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	log.Println(message)
	showMessage("CFST 面板启动失败", message)
	os.Exit(1)
}

// listenFirstAvailable 监听指定地址；若端口被占用，则依次尝试后续端口。
func listenFirstAvailable(listen string) (net.Listener, string, error) {
	host, portStr, err := net.SplitHostPort(listen)
	if err != nil {
		return nil, "", err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, "", err
	}
	if port == 0 {
		ln, err := net.Listen("tcp", listen)
		if err != nil {
			return nil, "", err
		}
		return ln, displayAddr(host, ln), nil
	}
	for i := 0; i < 30; i++ {
		addr := net.JoinHostPort(host, strconv.Itoa(port+i))
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, displayAddr(host, ln), nil
		}
	}
	return nil, "", fmt.Errorf("%s 起连续 30 个端口都被占用", listen)
}

func displayAddr(host string, ln net.Listener) string {
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return ln.Addr().String()
	}
	h := host
	if h == "" || h == "0.0.0.0" || h == "::" {
		h = "127.0.0.1"
	}
	return net.JoinHostPort(h, strconv.Itoa(tcpAddr.Port))
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
