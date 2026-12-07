package executor

import "github.com/solan30003/xxl-job-sdk-go/protocol"

// LogHandler 负责向 Admin 返回某个 LogID 的日志分页。
//
// 默认实现只返回占位内容。生产环境应将任务日志写入可按 LogID 查询的
// 日志存储，再通过该接口读取。
type LogHandler func(protocol.LogParam) protocol.Return[protocol.LogResult]

func defaultLogHandler(param protocol.LogParam) protocol.Return[protocol.LogResult] {
	return protocol.Return[protocol.LogResult]{
		Code: protocol.SuccessCode,
		Content: protocol.LogResult{
			FromLineNum: param.FromLineNum,
			ToLineNum:   param.FromLineNum,
			LogContent:  "no log handler configured",
			IsEnd:       true,
		},
	}
}

func requestErrorLogHandler(err error) protocol.Return[protocol.LogResult] {
	return protocol.Return[protocol.LogResult]{
		Code: protocol.FailureCode,
		Msg:  "invalid log request",
		Content: protocol.LogResult{
			LogContent: err.Error(),
			IsEnd:      true,
		},
	}
}
