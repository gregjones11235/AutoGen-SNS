package main

import (
	"os"

	"k8s.io/component-base/cli"
	_ "k8s.io/component-base/logs/json/register" // 启用 JSON 日志格式
	"k8s.io/kubernetes/cmd/kube-scheduler/app"
)

// 自定义 scheduler = 复用 K8s 官方 kube-scheduler 二进制，再把自己的 plugin
// 通过 app.WithPlugin 注册进去。
//
// 这就是 scheduler-framework 的设计哲学：不要从零写 scheduler，
// 而是在标准 scheduler 的扩展点（PreFilter/Filter/Score/Reserve/Permit/Bind 等）
// 上插 plugin。可以同时跑默认 scheduler 和自定义 scheduler，
// pod 通过 spec.schedulerName 指定走哪个。
func main() {
	command := app.NewSchedulerCommand(
		app.WithPlugin(Name, New),
	)
	code := cli.Run(command)
	os.Exit(code)
}
