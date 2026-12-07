package protocol

// Success 构造成功的字符串响应。
func Success(msg string) Return[string] {
	return Return[string]{
		Code: SuccessCode,
		Msg:  msg,
	}
}

// Failure 构造失败的字符串响应。
func Failure(msg string) Return[string] {
	return Return[string]{
		Code: FailureCode,
		Msg:  msg,
	}
}
