package notify

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// Notify displays a native macOS system notification if on darwin
func Notify(title, message string) {
	if runtime.GOOS != "darwin" {
		return
	}

	titleEscaped := strings.ReplaceAll(title, `"`, `\"`)
	msgEscaped := strings.ReplaceAll(message, `"`, `\"`)

	script := fmt.Sprintf(`display notification "%s" with title "%s"`, msgEscaped, titleEscaped)
	cmd := exec.Command("osascript", "-e", script)
	_ = cmd.Run()
}
