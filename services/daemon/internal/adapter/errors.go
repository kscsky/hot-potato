package adapter

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrExecutableNotFound = errors.New("agent CLI executable not found")
	ErrStart              = errors.New("agent CLI failed to start")
	ErrExit               = errors.New("agent CLI exited with a non-zero status")
	ErrInvalidHandoff     = errors.New("agent output is not a single valid handoff JSON")
	ErrInvalidInvocation  = errors.New("agent invocation produced no usable result")
	ErrTimeout            = errors.New("agent run timed out")
	ErrCancelled          = errors.New("agent run was cancelled")
)

type ExitError struct {
	Code       int
	StderrTail string
}

func (e *ExitError) Error() string {
	if e.StderrTail == "" {
		return fmt.Sprintf("%s: exit code %d", ErrExit, e.Code)
	}
	return fmt.Sprintf("%s: exit code %d: %s", ErrExit, e.Code, e.StderrTail)
}

func (e *ExitError) Unwrap() error {
	return ErrExit
}

// OutputError 包装解析失败，携带模型的原始输出（截断到 64KB），
// 供 daemon 留档并在 UI 展开——不再只丢一句 no usable result。
type OutputError struct {
	Raw string
	Err error
}

func (e *OutputError) Error() string { return e.Err.Error() }
func (e *OutputError) Unwrap() error { return e.Err }

// RawFailureOutput 尽力取出失败时模型/进程的原始输出，用于留档。
func RawFailureOutput(err error) string {
	var out *OutputError
	if errors.As(err, &out) && strings.TrimSpace(out.Raw) != "" {
		return out.Raw
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.StderrTail
	}
	return ""
}

// 失败分类：回答「是谁的问题」，决定平台是否自动重试。
//   - infra    基础设施故障：网关 5xx、网络断开、CLI 环境缺失——平台自动指数退避重试
//   - parse    结果解析失败：进程正常但输出缺契约——模型的事，不自动重试
//   - exit     进程退出码非零：按 stderr 细分，无法归因到网关时归这里
//   - timeout  超时：进程活着但没收敛——不自动重试，给续跑/拆小出路
const (
	ClassInfra   = "infra"
	ClassParse   = "parse"
	ClassExit    = "exit"
	ClassTimeout = "timeout"
)

// 网关/网络特征：出现在 stderr 或错误消息里即判为基础设施故障。
var infraPatterns = []string{
	"502 bad gateway", "503 service unavailable", "504 gateway timeout",
	"bad gateway", "server: 5", "tengine",
	"connection refused", "connection reset", "no such host",
	"i/o timeout", "transport terminated", "eof",
}

// ClassifyFailure 把运行错误归为四类之一，并给出展示用子类（如「网关错误 502」）。
func ClassifyFailure(err error) (class, subtype string) {
	switch {
	case errors.Is(err, ErrTimeout):
		return ClassTimeout, "执行超时"
	case errors.Is(err, ErrInvalidHandoff), errors.Is(err, ErrInvalidInvocation):
		return ClassParse, "输出缺少交接契约"
	case errors.Is(err, ErrExecutableNotFound):
		return ClassInfra, "CLI 未安装"
	case errors.Is(err, ErrStart):
		return ClassInfra, "进程启动失败"
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		if pattern := matchInfra(exit.StderrTail); pattern != "" {
			return ClassInfra, gatewaySubtype(exit.StderrTail)
		}
		return ClassExit, fmt.Sprintf("exit code %d", exit.Code)
	}
	if matchInfra(err.Error()) != "" {
		return ClassInfra, gatewaySubtype(err.Error())
	}
	// 兜底：既不是退出码也不是解析/超时，多为平台内部错误（目录、上传等）。
	return ClassInfra, "平台内部错误"
}

// RetryableClass 只有基础设施故障值得自动重试；模型犯蠢重试无意义。
func RetryableClass(class string) bool {
	return class == ClassInfra
}

func matchInfra(text string) string {
	lowered := strings.ToLower(text)
	for _, pattern := range infraPatterns {
		if strings.Contains(lowered, pattern) {
			return pattern
		}
	}
	return ""
}

func gatewaySubtype(text string) string {
	lowered := strings.ToLower(text)
	switch {
	case strings.Contains(lowered, "502"):
		return "网关错误 502"
	case strings.Contains(lowered, "503"):
		return "网关错误 503"
	case strings.Contains(lowered, "504"):
		return "网关错误 504"
	case strings.Contains(lowered, "connection refused"),
		strings.Contains(lowered, "no such host"),
		strings.Contains(lowered, "i/o timeout"):
		return "网络不可达"
	default:
		return "网关/网络故障"
	}
}
