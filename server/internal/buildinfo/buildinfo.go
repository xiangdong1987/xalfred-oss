// Package buildinfo 提供运行中服务的版本信息（发版镜像构建时以环境变量写入）。
package buildinfo

import "os"

// Version 发版版本号（如 0.3.0，取自 server-v* 标签）；本地或非发版构建为 "dev"。
func Version() string {
	if v := os.Getenv("RELEASE_VERSION"); v != "" {
		return v
	}
	return "dev"
}

// Sha 发版对应的 git 提交；本地运行为空。
func Sha() string { return os.Getenv("RELEASE_SHA") }
