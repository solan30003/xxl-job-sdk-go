package executor

import (
	"context"
	"fmt"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

// postAdmin 统一限制单次 Admin 请求的最长耗时。
func (e *Executor) postAdmin(ctx context.Context, action string, body any, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}

	requestCtx, cancel := context.WithTimeout(ctx, e.config.HTTPTimeout)
	defer cancel()
	if err := e.client.PostJSON(requestCtx, action, body, out); err != nil {
		return err
	}
	return nil
}

func checkReturn(action string, result protocol.Return[string]) error {
	if result.Code != protocol.SuccessCode {
		return fmt.Errorf("%s failed with code %d: %s", action, result.Code, result.Msg)
	}
	return nil
}
