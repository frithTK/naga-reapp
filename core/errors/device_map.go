package errors

import (
	"encoding/json"
	"strings"
)

// MapDevice classifies go-ios stdout+stderr. Log lines with level=WARN about
// the missing agent are ignored: they print on every invocation.
func MapDevice(out string) *E {
	raw := Redact(out)
	if isOnlyAgentWarn(out) && !looksLikeFailure(out) {
		return nil
	}

	lower := strings.ToLower(out)
	listingFailed := strings.Contains(lower, "failed getting device list") || strings.Contains(lower, "failed getting devicelist")
	if listingFailed && (strings.Contains(lower, "eof") || strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe")) {
		return New(EnvMissingDeviceStack, "не удалось связаться со службой подключения iPhone").
			WithHint("проверьте службу USB и подключение телефона").WithRetry().WithRaw(raw)
	}

	if strings.Contains(lower, "usbmuxd") &&
		(strings.Contains(lower, "connection refused") ||
			strings.Contains(lower, "no such file") ||
			strings.Contains(lower, "cannot connect")) {
		return New(EnvMissingDeviceStack, "служба USB к iPhone не запущена").
			WithHint("systemctl start usbmuxd").
			WithRetry().
			WithRaw(raw)
	}

	if strings.Contains(lower, "device not found") || strings.Contains(lower, "could not find device") {
		return New(DeviceNotFound, "телефон не найден на кабеле").
			WithHint("проверьте кабель и разблокируйте экран").
			WithRetry().
			WithRaw(raw)
	}

	if strings.Contains(lower, "passwordprotected") && strings.Contains(lower, "true") {
		return New(DeviceLocked, "телефон заблокирован").
			WithHint("разблокируйте экран и повторите").
			WithRetry().
			WithRaw(raw)
	}
	if strings.Contains(lower, "locked") && (strings.Contains(lower, "device") || strings.Contains(lower, "lockdownd")) {
		return New(DeviceLocked, "телефон заблокирован").
			WithHint("разблокируйте экран и повторите").
			WithRetry().
			WithRaw(raw)
	}

	if strings.Contains(lower, "not paired") ||
		strings.Contains(lower, "pairingdialog") ||
		strings.Contains(lower, "invalid host id") ||
		strings.Contains(lower, "pair_record") {
		return New(DeviceNotPaired, "компьютер не сопряжён с этим iPhone").
			WithHint("разблокируйте телефон и подтвердите «Доверять»").
			WithRaw(raw)
	}

	if strings.Contains(lower, "applicationverificationfailed") ||
		strings.Contains(lower, "application verification") {
		return New(AccountMismatchOnDevice, "на iPhone другой Apple Account, чем тот, что владеет лицензией").
			WithRaw(raw)
	}

	if strings.Contains(lower, "invalidsinf") {
		return New(InstallFailed, "подписи Apple не подошли к этому пакету").
			WithHint("магазин отдал лицензию не от той сборки — попробуйте другую версию").
			WithRaw(raw)
	}

	if strings.Contains(lower, "install") && (strings.Contains(lower, "error") || strings.Contains(lower, "failed")) {
		msg := firstErrorMsg(out)
		if msg == "" {
			msg = "установка на устройство не удалась"
		}
		return New(InstallFailed, msg).WithRaw(raw)
	}

	if looksLikeFailure(out) {
		msg := firstErrorMsg(out)
		if msg == "" {
			msg = "команда к устройству завершилась ошибкой"
		}
		return New(InstallFailed, msg).WithRaw(raw)
	}
	return nil
}

func looksLikeFailure(out string) bool {
	lower := strings.ToLower(out)
	if strings.Contains(lower, `"level":"error"`) || strings.Contains(lower, `"level": "error"`) {
		return true
	}
	if strings.Contains(lower, "failed getting device list") || strings.Contains(lower, "failed getting devicelist") {
		return true
	}
	return false
}

func isOnlyAgentWarn(out string) bool {
	hasWarn := strings.Contains(out, "go-ios agent is not running")
	hasError := strings.Contains(strings.ToLower(out), `"level":"error"`) ||
		strings.Contains(strings.ToLower(out), `"level": "error"`)
	return hasWarn && !hasError
}

func firstErrorMsg(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		level, _ := m["level"].(string)
		if !strings.EqualFold(level, "ERROR") && !strings.EqualFold(level, "error") {
			continue
		}
		if msg, ok := m["msg"].(string); ok && msg != "" {
			if errv, ok := m["err"].(string); ok && errv != "" {
				return msg + ": " + errv
			}
			return msg
		}
	}
	return ""
}
