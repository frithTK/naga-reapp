package errors

import (
	"regexp"
	"strings"
)

type AppleHint struct {
	HadAuthCode bool
	IsLogin     bool
}

var (
	reFailureType = regexp.MustCompile(`(?i)failureType(?:</key>\s*<string>|\s*=\s*)"?(\d+|-?\d+)"?`)
	reCustomer    = regexp.MustCompile(`(?i)customerMessage(?:</key>\s*<string>|\s*=\s*)"?([^<\n"]+)"?`)
	reEmptyAuth   = regexp.MustCompile(`(?i)empty response \(HTTP (204|404|429|5\d\d)(?:[ )])`)
	reAuthStatus  = regexp.MustCompile(`auth response status[^\n]*\bstatus=(\d{3})\b`)
	reANSI        = regexp.MustCompile(`\x1b\[[0-9;]*m`)
)

// MapApple classifies ipatool stdout+stderr. Prefer failureType/customerMessage
// from --verbose over the tool's own English sentence: ipatool maps 5002 to
// "license already exists", which Apple does not say.
func MapApple(out string, hint AppleHint) *E {
	raw := Redact(StripProgress(out))
	lower := strings.ToLower(out)
	if sapCacheDenied(lower) {
		return New(SAPCacheDenied, "не удалось записать кэш подписи Apple").
			WithHint("кэш должен лежать в каталоге пользователя, не в папке программы").
			WithRaw(raw)
	}
	if hint.IsLogin && retryableAuthResponse(out) {
		return New(AppleAuthUnavailable, "Apple не вернула ответ на запрос входа").
			WithHint("подождите минуту и повторите вход").WithRetry().WithRaw(raw)
	}
	if strings.Contains(lower, "recovery delivery identity mismatch") || strings.Contains(lower, "recovery package identity mismatch") ||
		strings.Contains(lower, "recovery package version mismatch") {
		return New("STORE_DELIVERY_MISMATCH", "полученный пакет не совпал с выбранным приложением или версией").WithRaw(raw)
	}

	if strings.Contains(lower, "download recovery session expired") {
		return New(SessionExpired, "сессия магазина истекла").WithHint("войдите в Apple Account снова").WithRaw(raw)
	}
	if strings.Contains(lower, "download recovery device verification required") {
		return New("STORE_DEVICE_VERIFICATION_REQUIRED", "Apple просит подтвердить компьютер для загрузки").WithRaw(raw)
	}
	if strings.Contains(lower, "download recovery terms acceptance required") {
		return New("STORE_TERMS_REQUIRED", "Apple просит принять условия магазина").WithRaw(raw)
	}
	if strings.Contains(lower, "download recovery helper unavailable") {
		return New("STORE_RECOVERY_UNAVAILABLE", "в сборке отсутствует компонент повторной загрузки").WithRaw(raw)
	}
	if strings.Contains(lower, "download recovery authorization") || strings.Contains(lower, "download recovery helper") ||
		strings.Contains(lower, "download recovery cache") || strings.Contains(lower, "download recovery identity") {
		return New("STORE_RECOVERY_FAILED", "не удалось подготовить повторную загрузку").WithRetry().WithRaw(raw)
	}
	if strings.Contains(lower, "download recovery apple store error (5002)") {
		return New(TransientStoreError, "магазин ответил неизвестной ошибкой").WithRetry().WithRaw(raw)
	}

	if strings.Contains(lower, "failed to read 2fa") || strings.Contains(lower, "os error 6") {
		if hint.IsLogin && !hint.HadAuthCode {
			return loginRejected(hint, raw)
		}
		return New(Internal, "не удалось открыть терминал для ввода пароля").
			WithHint("pty не поднялся").
			WithRaw(raw)
	}

	if hint.IsLogin && !hint.HadAuthCode && codeReadAborted(lower) {
		return loginRejected(hint, raw)
	}

	if strings.Contains(lower, "password required in non-interactive") ||
		strings.Contains(lower, "failed to read password") {
		if hint.IsLogin {
			return New(Internal, "вход не принял пароль").
				WithHint("повторите вход из окна приложения").
				WithRaw(raw)
		}
		return New(Internal, "не удалось открыть терминал для ввода пароля").
			WithHint("pty не поднялся").
			WithRaw(raw)
	}

	if strings.Contains(lower, "failed to patch ipa") {
		msg := "пакет скачался, но не удалось сохранить файл"
		if strings.Contains(lower, "is a directory") || strings.Contains(lower, "os error 21") {
			msg = "пакет скачался, но путь сохранения оказался папкой"
		}
		return New(Internal, msg).WithRaw(raw)
	}

	if strings.Contains(lower, "empty songlist") {
		return New(OwnedButNotServed, "Apple не вернула пакет приложения").
			WithRaw(raw)
	}

	if strings.Contains(lower, "license not found") || strings.Contains(out, "9610") {
		return New(AppNotOwned, "Apple не подтвердила лицензию для этого запроса").
			WithRaw(raw)
	}

	if strings.Contains(lower, "app not found") {
		return New(AppUnavailable, "приложение не найдено в витрине аккаунта").
			WithRaw(raw)
	}

	if strings.Contains(lower, "password token expired") ||
		strings.Contains(lower, "sign-in required") ||
		strings.Contains(lower, "token expired") {
		return New(SessionExpired, "сессия магазина истекла").
			WithHint("войдите в Apple Account снова").
			WithRetry().
			WithRaw(raw)
	}

	if strings.Contains(lower, "not logged in") {
		return New(NotLoggedIn, "вход в Apple Account не выполнен").
			WithHint("откройте экран «Аккаунт» и войдите").
			WithRaw(raw)
	}

	ft := findSub(reFailureType, out)
	msg := findSub(reCustomer, out)

	if ft == "5002" {
		if strings.Contains(strings.ToLower(msg), "no longer available") {
			return New(AppUnavailable, "разработчик снял приложение с витрины").
				WithRaw(raw)
		}
		// "An unknown error has occurred" and anything else under 5002.
		return New(TransientStoreError, "магазин ответил неизвестной ошибкой").
			WithRetry().
			WithRaw(raw)
	}

	switch ft {
	case "2034", "2042":
		return New(SessionExpired, "сессия магазина истекла").
			WithHint("войдите в Apple Account снова").
			WithRetry().
			WithRaw(raw)
	case "1008":
		return New(SessionExpired, "Apple просит подтвердить устройство").
			WithRetry().
			WithRaw(raw)
	case "9610":
		return New(AppNotOwned, "Apple не подтвердила лицензию для этого запроса").
			WithRaw(raw)
	case "-5000":
		return loginRejected(hint, raw)
	}

	if ft != "5002" && ft != "9610" && (strings.Contains(lower, "403 forbidden") || strings.Contains(lower, "status code: 403") || strings.Contains(lower, "http 403")) {
		return New(StoreForbidden, "магазин ответил 403").WithRaw(raw)
	}

	if strings.Contains(msg, "BadLogin") || strings.Contains(msg, "MZFinance.BadLogin") ||
		strings.Contains(lower, "login rejected") || strings.Contains(lower, "authcoderequired") ||
		strings.Contains(lower, "two-factor") {
		return loginRejected(hint, raw)
	}

	// ipatool's own sentence is untrustworthy; never show "license already exists".
	if strings.Contains(lower, "license already exists") {
		return New(TransientStoreError, "магазин ответил неизвестной ошибкой").
			WithRetry().
			WithRaw(raw)
	}

	if strings.TrimSpace(out) == "" {
		return New(AppleServiceChanged, "инструмент магазина не вернул ни ответа, ни ошибки").
			WithRaw(raw)
	}

	return New(AppleServiceChanged, "магазин ответил так, как ядро ещё не умеет разбирать").
		WithRaw(raw)
}

func sapCacheDenied(lower string) bool {
	if !strings.Contains(lower, "os error 5") && !strings.Contains(lower, "отказано в доступе") {
		return false
	}
	return strings.Contains(lower, "sap") || strings.Contains(lower, "unicorn") || strings.Contains(lower, ".ipatool")
}

func retryableAuthResponse(out string) bool {
	lower := strings.ToLower(out)
	if strings.Contains(lower, "operation timed out") || strings.Contains(lower, "failed to fetch bag") {
		return true
	}
	if reEmptyAuth.MatchString(out) {
		return true
	}
	statuses := reAuthStatus.FindAllStringSubmatch(reANSI.ReplaceAllString(out, ""), -1)
	if len(statuses) == 0 {
		return false
	}
	status := statuses[len(statuses)-1][1]
	return status == "204" || status == "404" || status == "429" || strings.HasPrefix(status, "5")
}

func codeReadAborted(lower string) bool {
	return strings.Contains(lower, "unexpected end of file") ||
		strings.Contains(lower, "unexpected eof") ||
		strings.Contains(lower, "failed to fill whole buffer")
}

func loginRejected(hint AppleHint, raw string) *E {
	if hint.HadAuthCode {
		return New(BadCredentials, "Apple отклонила вход. Если пришёл код — проверьте его; если кода нет — проверьте пароль.").
			WithRaw(raw)
	}
	return New(Needs2FA, "Apple отклонила вход. Если пришёл код — введите его; если кода нет — проверьте пароль.").
		WithRaw(raw)
}

func findSub(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// IsTransient5002 reports whether MapApple would retry this output.
func IsTransient5002(err error) bool {
	e, ok := err.(*E)
	return ok && e.Code == TransientStoreError
}
