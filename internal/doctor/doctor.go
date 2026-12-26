package doctor

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/local/warplink/internal/audio"
	"github.com/local/warplink/internal/engine"
	"github.com/local/warplink/internal/tunnel"
)

type CheckStatus string

const (
	StatusOK    CheckStatus = "ok"
	StatusWarn  CheckStatus = "warn"
	StatusError CheckStatus = "error"
)

type CheckItem struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Status     CheckStatus `json:"status"`
	Detail     string      `json:"detail"`
	CanAutoFix bool        `json:"can_auto_fix"`
	NeedsAdmin bool        `json:"needs_admin"`
	FixLabel   string      `json:"fix_label,omitempty"`
}

type DoctorReport struct {
	Checks     []CheckItem `json:"checks"`
	OKCount    int         `json:"ok_count"`
	TotalCount int         `json:"total_count"`
	Message    string      `json:"message,omitempty"`
}

type Environment struct {
	HostDir          string
	Runtime          engine.RuntimeStatus
	Moonlight        *engine.MoonlightRunner
	EchoCancel       *audio.EchoCanceller
	HostBasePort     int
	LocalSrvRunning  bool
	RadminIP         string
	IsRadmin         bool
	ExecutablePath   string
	ZapretRoots      []string // optional override for tests
	UpdateHostPort   func(newPort int) error
}

func Run(env Environment) DoctorReport {
	checks := []CheckItem{
		checkRadminNet(env),
		checkFirewall(env),
		checkZapret(env),
		checkApolloService(env),
		checkApolloPorts(env),
		checkMoonlightINI(env),
		checkDrivers(env),
		checkAudioSink(env),
	}
	ok := 0
	for _, c := range checks {
		if c.Status == StatusOK {
			ok++
		}
	}
	return DoctorReport{
		Checks:     checks,
		OKCount:    ok,
		TotalCount: len(checks),
	}
}

func Fix(env Environment, id string) (DoctorReport, error) {
	var fixErr error
	switch id {
	case "firewall":
		fixErr = fixFirewall(env)
	case "zapret":
		fixErr = fixZapret(env)
	case "apollo_service":
		fixErr = fixApolloService(env)
	case "apollo_ports":
		fixErr = fixApolloPorts(env)
	case "moonlight_ini":
		fixErr = fixMoonlightINI(env)
	case "audio_sink":
		fixErr = fixAudioSink(env)
	default:
		fixErr = fmt.Errorf("автофикс для %q не предусмотрен", id)
	}
	rep := Run(env)
	if fixErr != nil {
		rep.Message = fixErr.Error()
		return rep, fixErr
	}
	rep.Message = "Исправление применено"
	return rep, nil
}

func FixAll(env Environment) (DoctorReport, error) {
	rep := Run(env)
	var errs []string
	for _, c := range rep.Checks {
		if c.Status != StatusOK && c.CanAutoFix {
			if _, err := Fix(env, c.ID); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", c.Title, err))
			}
		}
	}
	final := Run(env)
	if len(errs) > 0 {
		final.Message = strings.Join(errs, "; ")
		return final, fmt.Errorf("%s", final.Message)
	}
	final.Message = "Все доступные автофиксы выполнены"
	return final, nil
}

func checkRadminNet(env Environment) CheckItem {
	if env.IsRadmin && env.RadminIP != "" {
		portInfo := "порт 8080 слушает"
		if !env.LocalSrvRunning {
			if ln, err := net.Listen("tcp", ":8080"); err == nil {
				_ = ln.Close()
				portInfo = "порт 8080 свободен"
			} else {
				return CheckItem{
					ID:     "radmin_net",
					Title:  "Сеть Radmin VPN и порт 8080",
					Status: StatusWarn,
					Detail: fmt.Sprintf("Radmin IP %s найден, но порт 8080 занят другим процессом", env.RadminIP),
				}
			}
		}
		return CheckItem{
			ID:     "radmin_net",
			Title:  "Сеть Radmin VPN и порт 8080",
			Status: StatusOK,
			Detail: fmt.Sprintf("Активен Radmin VPN (%s), %s", env.RadminIP, portInfo),
		}
	}
	return CheckItem{
		ID:     "radmin_net",
		Title:  "Сеть Radmin VPN и порт 8080",
		Status: StatusWarn,
		Detail: fmt.Sprintf("Интерфейс Radmin VPN (26.x.x.x) не найден (текущий IP: %s). Включи Radmin для комнат без VPS.", env.RadminIP),
	}
}

func checkApolloPorts(env Environment) CheckItem {
	port := env.HostBasePort
	if port == 47989 {
		return CheckItem{
			ID:         "apollo_ports",
			Title:      "Порты Apollo / Sunshine",
			Status:     StatusWarn,
			Detail:     "Используется порт 47989 — возможен конфликт с системной службой ApolloService.",
			CanAutoFix: env.UpdateHostPort != nil,
			FixLabel:   "Перенести на 48200+",
		}
	}
	free := tunnel.PickFreeHostBasePort(port)
	if free == 0 {
		return CheckItem{
			ID:         "apollo_ports",
			Title:      "Порты Apollo / Sunshine",
			Status:     StatusError,
			Detail:     "Не удалось подобрать свободный порт хоста.",
			CanAutoFix: false,
		}
	}
	if free != port {
		return CheckItem{
			ID:         "apollo_ports",
			Title:      "Порты Apollo / Sunshine",
			Status:     StatusWarn,
			Detail:     fmt.Sprintf("Порт %d занят (рекомендуется переключить на %d).", port, free),
			CanAutoFix: env.UpdateHostPort != nil,
			FixLabel:   fmt.Sprintf("Сменить на %d", free),
		}
	}
	return CheckItem{
		ID:     "apollo_ports",
		Title:  "Порты Apollo / Sunshine",
		Status: StatusOK,
		Detail: fmt.Sprintf("Порт хоста %d свободен (конфликта с системным 47989 нет).", port),
	}
}

func fixApolloPorts(env Environment) error {
	if env.UpdateHostPort == nil {
		return fmt.Errorf("смена порта не настроена")
	}
	preferred := env.HostBasePort
	if preferred == 47989 || preferred < 1029 {
		preferred = 48200
	}
	free := tunnel.PickFreeHostBasePort(preferred)
	if free == 0 {
		return fmt.Errorf("свободный порт хоста не найден")
	}
	return env.UpdateHostPort(free)
}

func checkMoonlightINI(env Environment) CheckItem {
	if env.Moonlight == nil {
		return CheckItem{
			ID:     "moonlight_ini",
			Title:  "Конфиг Moonlight.ini",
			Status: StatusOK,
			Detail: "Moonlight ещё не инициализирован.",
		}
	}
	iniPath := env.Moonlight.PortableINIPath()
	raw, err := os.ReadFile(iniPath)
	if err != nil {
		if os.IsNotExist(err) {
			return CheckItem{
				ID:     "moonlight_ini",
				Title:  "Конфиг Moonlight.ini",
				Status: StatusOK,
				Detail: "Чистый профиль (записей пока нет).",
			}
		}
		return CheckItem{
			ID:     "moonlight_ini",
			Title:  "Конфиг Moonlight.ini",
			Status: StatusWarn,
			Detail: err.Error(),
		}
	}
	text := string(raw)
	staleCount := strings.Count(text, "127.0.0.2") + strings.Count(text, "\\localaddress=26.")
	if staleCount > 1 {
		return CheckItem{
			ID:         "moonlight_ini",
			Title:      "Конфиг Moonlight.ini",
			Status:     StatusWarn,
			Detail:     fmt.Sprintf("Найдены дублирующиеся/устаревшие записи хостов (%d шт.) — могут мешать подключению.", staleCount),
			CanAutoFix: true,
			FixLabel:   "Очистить дубли",
		}
	}
	return CheckItem{
		ID:     "moonlight_ini",
		Title:  "Конфиг Moonlight.ini",
		Status: StatusOK,
		Detail: "Дублей и старых записей 127.0.0.2 / 26.x.x.x не обнаружено.",
	}
}

func fixMoonlightINI(env Environment) error {
	if env.Moonlight == nil {
		return nil
	}
	return env.Moonlight.PruneStaleHosts("", "")
}

func checkDrivers(env Environment) CheckItem {
	vg := env.Runtime.ViGEmBusInstalled
	sv := env.Runtime.SudoVDAInstalled
	if vg && sv {
		return CheckItem{
			ID:     "drivers",
			Title:  "Драйверы ViGEmBus и SudoVDA",
			Status: StatusOK,
			Detail: "ViGEmBus и SudoVDA установлены. Подсказка: при физическом геймпаде на хосте для порядка P1/P2 используй HIDHide (Apollo 0.4.6 не меняет слоты по API).",
		}
	}
	var missing []string
	if !vg {
		missing = append(missing, "ViGEmBus (геймпады)")
	}
	if !sv {
		missing = append(missing, "SudoVDA (виртуальный дисплей)")
	}
	return CheckItem{
		ID:     "drivers",
		Title:  "Драйверы ViGEmBus и SudoVDA",
		Status: StatusWarn,
		Detail: "Не найдены: " + strings.Join(missing, ", ") + ". Поставь через Apollo (вкладка «Рантайм»).",
	}
}

func checkAudioSink(env Environment) CheckItem {
	if env.EchoCancel == nil {
		return CheckItem{
			ID:     "audio_sink",
			Title:  "Аудиовыход и Discord Echo Cancel",
			Status: StatusOK,
			Detail: "Модуль аудио не инициализирован.",
		}
	}
	restorePath := filepath.Join(env.HostDir, "audio_restore.json")
	if _, err := os.Stat(restorePath); err == nil {
		return CheckItem{
			ID:         "audio_sink",
			Title:      "Аудиовыход и Discord Echo Cancel",
			Status:     StatusWarn,
			Detail:     "Найден audio_restore.json — после прошлого сбоя мог застрять Steam Streaming Speakers.",
			CanAutoFix: true,
			FixLabel:   "Восстановить звук",
		}
	}
	st := env.EchoCancel.Status(true)
	if !st.Available {
		return CheckItem{
			ID:     "audio_sink",
			Title:  "Аудиовыход и Discord Echo Cancel",
			Status: StatusWarn,
			Detail: st.Error,
		}
	}
	if strings.Contains(strings.ToLower(st.RealDeviceName), "steam streaming") {
		return CheckItem{
			ID:         "audio_sink",
			Title:      "Аудиовыход и Discord Echo Cancel",
			Status:     StatusWarn,
			Detail:     "Устройством по умолчанию стоит Steam Streaming Speakers.",
			CanAutoFix: true,
			FixLabel:   "Восстановить динамики",
		}
	}
	return CheckItem{
		ID:     "audio_sink",
		Title:  "Аудиовыход и Discord Echo Cancel",
		Status: StatusOK,
		Detail: fmt.Sprintf("Основной выход: %s (мост эхоподавления готов).", st.RealDeviceName),
	}
}

func fixAudioSink(env Environment) error {
	return audio.RestoreIfNeeded(env.HostDir)
}

func zapretExcludePaths(roots []string) (ipsetPaths, listPaths []string) {
	for _, root := range roots {
		listsDir := filepath.Join(root, "lists")
		if info, err := os.Stat(listsDir); err != nil || !info.IsDir() {
			continue
		}
		ipsetPaths = append(ipsetPaths, filepath.Join(listsDir, "ipset-exclude-user.txt"))
		listPaths = append(listPaths, filepath.Join(listsDir, "list-exclude-user.txt"))
	}
	return ipsetPaths, listPaths
}

func fileContainsLine(path, needle string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.EqualFold(strings.TrimSpace(sc.Text()), needle) {
			return true
		}
	}
	return false
}

func appendLineUnique(path, line string) error {
	if fileContainsLine(path, line) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := os.ReadFile(path)
	prefix := ""
	if len(data) > 0 && data[len(data)-1] != '\n' {
		prefix = "\n"
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(prefix + line + "\n")
	return err
}

func checkZapret(env Environment) CheckItem {
	roots := env.ZapretRoots
	if len(roots) == 0 {
		roots = findZapretRoots()
	}
	if len(roots) == 0 {
		return CheckItem{
			ID:     "zapret",
			Title:  "Исключения Zapret для Radmin",
			Status: StatusOK,
			Detail: "Папки Zapret не обнаружены (конфликта DPI-обхода с Radmin нет).",
		}
	}
	ipsets, lists := zapretExcludePaths(roots)
	if len(ipsets) == 0 {
		return CheckItem{
			ID:     "zapret",
			Title:  "Исключения Zapret для Radmin",
			Status: StatusOK,
			Detail: fmt.Sprintf("Найдено %d папок Zapret, подпапка lists/ отсутствует.", len(roots)),
		}
	}
	missing := 0
	for _, p := range ipsets {
		if !fileContainsLine(p, "26.0.0.0/8") {
			missing++
		}
	}
	for _, p := range lists {
		if !fileContainsLine(p, "radmin-vpn.com") {
			missing++
		}
	}
	if missing > 0 {
		return CheckItem{
			ID:         "zapret",
			Title:      "Исключения Zapret для Radmin",
			Status:     StatusWarn,
			Detail:     fmt.Sprintf("В %s не хватает исключений 26.0.0.0/8 и/или radmin-vpn.com (%d записей).", filepath.Base(roots[0]), missing),
			CanAutoFix: true,
			FixLabel:   "Добавить исключения",
		}
	}
	return CheckItem{
		ID:     "zapret",
		Title:  "Исключения Zapret для Radmin",
		Status: StatusOK,
		Detail: fmt.Sprintf("Radmin (26.0.0.0/8 и radmin-vpn.com) уже в исключениях %s.", filepath.Base(roots[0])),
	}
}

func fixZapret(env Environment) error {
	roots := env.ZapretRoots
	if len(roots) == 0 {
		roots = findZapretRoots()
	}
	ipsets, lists := zapretExcludePaths(roots)
	for _, p := range ipsets {
		if err := appendLineUnique(p, "26.0.0.0/8"); err != nil {
			return err
		}
	}
	for _, p := range lists {
		if err := appendLineUnique(p, "radmin-vpn.com"); err != nil {
			return err
		}
	}
	return nil
}
