//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PowerCreateRequest / PowerSetRequest / PowerClearRequest 没有 x/sys 封装，
// 直接从 kernel32 取。
var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procPowerCreateRequest = kernel32.NewProc("PowerCreateRequest")
	procPowerSetRequest    = kernel32.NewProc("PowerSetRequest")
	procPowerClearRequest  = kernel32.NewProc("PowerClearRequest")
)

// POWER_REQUEST_TYPE 的枚举顺序是 DisplayRequired=0、SystemRequired=1、
// AwayModeRequired=2、ExecutionRequired=3。传 0 会变成「屏幕不灭」，
// 正是这里要避免的。
const powerRequestSystemRequired = 1

// POWER_REQUEST_CONTEXT_SIMPLE_STRING。
const powerRequestContextSimpleString = 1

// powerReasonContext 对应 C 的 REASON_CONTEXT。
//
// 末尾三个字段是 union 里最大的 Detailed 分支（HMODULE + 2×ULONG + LPWSTR*）
// 的占位。只写 Version、Flags 和字符串指针会让结构体比 C 的小，系统按自己的
// 布局读取时就踩到栈上别的内容。
type powerReasonContext struct {
	Version            uint32
	Flags              uint32
	SimpleReasonString *uint16
	_                  uint32
	_                  uint32
	_                  **uint16
}

// KeepAwake 请求系统在句柄释放前不进入空闲睡眠。
//
// 失败时返回错误，由调用方决定是否继续：拿不到请求只意味着任务可能被睡眠
// 打断，不该因此拒绝启动任务。
func KeepAwake() (*Awake, error) {
	// LazyProc.Call 在符号不存在时会 panic，而本包约定只返回错误；
	// 这三个接口从 Win7 起都有，缺了说明系统异常，降级为「不阻止睡眠」即可。
	for _, proc := range []*windows.LazyProc{procPowerCreateRequest, procPowerSetRequest, procPowerClearRequest} {
		if err := proc.Find(); err != nil {
			return nil, fmt.Errorf("platform: 当前系统缺少电源请求接口：%w", err)
		}
	}

	reason, err := windows.UTF16PtrFromString("CloudTrace 正在扫描或测速")
	if err != nil {
		return nil, fmt.Errorf("platform: 构造电源请求理由失败：%w", err)
	}

	ctx := powerReasonContext{
		Version:            0,
		Flags:              powerRequestContextSimpleString,
		SimpleReasonString: reason,
	}
	handle, _, callErr := procPowerCreateRequest.Call(uintptr(unsafe.Pointer(&ctx)))
	// 失败返回 INVALID_HANDLE_VALUE（全 1），不是 NULL。
	if handle == ^uintptr(0) {
		return nil, fmt.Errorf("platform: 创建电源请求失败：%w", callErr)
	}

	if ok, _, setErr := procPowerSetRequest.Call(handle, powerRequestSystemRequired); ok == 0 {
		_ = windows.CloseHandle(windows.Handle(handle))
		return nil, fmt.Errorf("platform: 启用电源请求失败：%w", setErr)
	}

	var once sync.Once
	return &Awake{release: func() {
		once.Do(func() {
			// Clear 失败也要关句柄：留着它只会让请求悬在系统里。
			_, _, _ = procPowerClearRequest.Call(handle, powerRequestSystemRequired)
			_ = windows.CloseHandle(windows.Handle(handle))
			// 系统可能在请求存续期间引用理由串，闭包捕获保证它活到这里。
			runtime.KeepAlive(reason)
		})
	}}, nil
}
