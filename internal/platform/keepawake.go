package platform

// Awake 是一次「任务运行期间不要进入系统空闲睡眠」的请求。
//
// 用对象级请求而不是 SetThreadExecutionState：后者作用于调用线程，Go 的
// goroutine 可能在任意 OS 线程上恢复，请求会随线程结束而失效。
//
// 零值可用：没有底层实现时 Release 什么也不做，调用方不必区分平台。
type Awake struct {
	release func()
}

// Release 撤销请求；重复调用与 nil 接收者都是安全的。
func (a *Awake) Release() {
	if a == nil || a.release == nil {
		return
	}
	a.release()
}
