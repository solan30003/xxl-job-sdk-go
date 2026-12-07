package executor

// Middleware 在任务业务函数外层增加日志、指标、Trace 或并发控制能力。
type Middleware func(TaskFunc) TaskFunc

// chain 使用倒序包装，保证 Use(a, b) 的调用顺序为 a -> b -> task。
func (e *Executor) chain(next TaskFunc) TaskFunc {
	e.middlewareMu.RLock()
	middlewares := append([]Middleware(nil), e.middlewares...)
	e.middlewareMu.RUnlock()

	for i := len(middlewares) - 1; i >= 0; i-- {
		next = middlewares[i](next)
	}
	return next
}
