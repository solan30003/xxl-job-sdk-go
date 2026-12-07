// Package executor 提供 XXL-JOB 3.1.1 Executor 协议、任务调度和生命周期管理。
//
// 调用方负责从自己的配置文件或 Secret Manager 读取访问令牌，再通过
// Config 显式传入。包本身不会搜索本地配置文件。
package executor
