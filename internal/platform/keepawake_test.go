package platform

import "testing"

func TestKeepAwakeReleaseIsIdempotent(t *testing.T) {
	awake, err := KeepAwake()
	if err != nil {
		// Windows CI 会真的建电源请求；失败按降级语义跳过，不判失败。
		t.Skipf("当前环境不支持电源请求：%v", err)
	}
	awake.Release()
	awake.Release()
}

func TestAwakeNilRelease(t *testing.T) {
	var awake *Awake
	awake.Release()
}
