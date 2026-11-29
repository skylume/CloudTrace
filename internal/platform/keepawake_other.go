//go:build !windows

package platform

// KeepAwake 在非 Windows 上不做任何事：这些系统没有等价的对象级请求，
// 挂机任务也不在支持范围内。
func KeepAwake() (*Awake, error) {
	return &Awake{}, nil
}
