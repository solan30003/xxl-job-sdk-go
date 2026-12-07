package executor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// decodeJSON 要求请求体只包含一个完整 JSON 值。
//
// json.Decoder 默认会忽略第一个值之后的额外内容。对网络接口而言，这会让
// 同一请求中夹带多个对象，因此这里显式检查 EOF。
func decodeJSON(reader io.Reader, out any) error {
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(out); err != nil {
		return err
	}

	var trailing any
	err := decoder.Decode(&trailing)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return fmt.Errorf("request body contains multiple JSON values")
	}
	return err
}
