//go:build !windows

package cursor

func NewInputInjector() *InputInjector {
	return newInputInjectorWithBackend(nil, nil)
}

func (i *InputInjector) Close() {}
