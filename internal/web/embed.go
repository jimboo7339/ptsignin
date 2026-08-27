// 来自Trae: 前端静态资源嵌入包，将 web/static 目录打包进二进制
package web

import "embed"

// Static 嵌入的前端静态资源 来自Trae
//
//go:embed static/*
var Static embed.FS
