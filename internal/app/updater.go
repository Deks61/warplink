package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// AppVersion can be overridden at build time via -ldflags "-X github.com/local/warplink/internal/app.AppVersion=v0.12.4".
var AppVersion = "v0.12.4"

const (
	githubUpdateRepo     = "Deks61/warplink"
	defaultGithubAPIBase = "https://api.github.com"
	changelogCacheTTL    = 10 * time.Minute
)

type UpdateInfo struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	Available      bool   `json:"available"`
	DownloadURL    string `json:"download_url"`
	ReleaseURL     string `json:"release_url"`
	Notes          string `json:"notes"`
}

type ReleaseEntry struct {
	Version     string `json:"version"`
	Title       string `json:"title"`
	Notes       string `json:"notes"`
	PublishedAt string `json:"published_at"`
	ReleaseURL  string `json:"release_url"`
	IsCurrent   bool   `json:"is_current"`
}

type ChangelogResponse struct {
	CurrentVersion string         `json:"current_version"`
	Source         string         `json:"source"` // "github" | "embedded"
	Releases       []ReleaseEntry `json:"releases"`
	Error          string         `json:"error,omitempty"`
}

var embeddedChangelog = []ReleaseEntry{
	{
		Version:     "v0.12.4",
		Title:       "Новый игривый морф-запуск WarpLink",
		PublishedAt: "2026-12-28",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.12.4",
		Notes: "- Полностью переработана анимация запуска (~1.65с, без колец и скучного прогрессбара): упругий squash-and-stretch дроп с микро-искрами, трансформация в логотип W с прыгающей точкой, выезд названия WarpLink (logo-to-wordmark) и перелёт логотипа прямо в заголовок",
	},
	{
		Version:     "v0.12.3",
		Title:       "Кинематографичный запуск и живые микроанимации интерфейса",
		PublishedAt: "2026-12-28",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.12.3",
		Notes: "- Новый запуск WarpLink (2.5с): оптические кольца, 3-слойная отрисовка логотипа с бегущей искрой, блик, сонар-импульс, кинетическое проявление букв, GPU-прогрессбар и плавный FLIP-перелёт логотипа в заголовок\n" +
			"- Кнопка «Посмотреть интро» в Настройках для мгновенного предпросмотра запуска\n" +
			"- Живые микроанимации по всему приложению: скользящая плашка и акцент-рельс в сайдбаре, направленные переходы вкладок, спотлайт за курсором и зум на карточках 16:9\n" +
			"- Физические пружинящие тумблеры, морф иконок копирования (Copy → Check), плавные модальные окна, аккордеон настроек, каскад диагностики и полоска таймера у тостов",
	},
	{
		Version:     "v0.12.2",
		Title:       "Детектор утечки звука Discord в стрим",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.12.2",
		Notes: "- Живой WASAPI-детектор утечки (IAudioSessionManager2): если Discord с experimental WebRTC ADM2 обошёл системный pin и открыл Steam Streaming Speakers напрямую, WarpLink сразу ловит это\n" +
			"- Честное жёлтое предупреждение на карточке хоста с точным названием устройства, которое нужно выбрать в Discord вместо Default",
	},
	{
		Version:     "v0.12.1",
		Title:       "Фикс пробития Direct UDP при Symmetric NAT + диагностика",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.12.1",
		Notes: "- Авто-обучение реального NAT-порта пира (learnCandidate) и немедленный встречный punch для замера RTT — пробивает Direct WAN даже при связке Cone NAT + Symmetric NAT\n" +
			"- Бейдж Direct UDP / Radmin в карточке «Гость на твоём ПК» в сайдбаре\n" +
			"- Логирование кандидатов и локальный эндпоинт 127.0.0.1:48299/debug/net",
	},
	{
		Version:     "v0.12.0",
		Title:       "Прямой WAN UDP в обход Radmin TcpRelay",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.12.0",
		Notes: "- Встроенный RFC 5389 STUN (Cloudflare / sipgate / Nextcloud / Google) прямо на сокете AmneziaWG — пробивает прямой WAN UDP между роутерами в обход медленного Radmin TcpRelay (153 мс → ~7–15 мс)\n" +
			"- Smart RTT Promotion: автоматическое переключение на прямой WAN/LAN маршрут прямо во время стрима, если Radmin оказался медленнее\n" +
			"- Честный бейдж маршрута в окне стрима: Direct UDP vs Radmin",
	},
	{
		Version:     "v0.11.2",
		Title:       "Кнопка проверки обновлений в шапке",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.11.2",
		Notes: "- Возвращена постоянная кнопка «Обновить» (проверка обновлений на GitHub) в верхнюю панель окна",
	},
	{
		Version:     "v0.11.1",
		Title:       "Хотфикс входа в комнату друга (room not found)",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.11.1",
		Notes: "- Исправлен баг в JoinRoom: DisconnectClient() вызывался после установки tempServerURL и сбрасывал подключение обратно на локальный 127.0.0.1:8080 перед отправкой join_room\n" +
			"- Очистка tempServerURL при создании собственной комнаты (CreateRoom)",
	},
	{
		Version:     "v0.11.0",
		Title:       "Два рабочих курсора, починка друзей и чистый выход без мусора в трее",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.11.0",
		Notes: "- Настоящий 2-й рабочий курсор: на экране хоста два отдельных курсора — оба могут кликать (ЛКМ/ПКМ/СКМ), крутить колесо и перетаскивать окна без борьбы за мышь\n" +
			"- Приоритет хоста через WH_MOUSE_LL, Smart Drag Lock, дедупликация EventID и поддержка PerMonitorV2 DPI\n" +
			"- Полностью починена система друзей: мгновенные обновления онлайна, тост входа в сеть, параллельный пинг раз в 4 сек, фикс инвайтов/стуков (<IP>#код) и реальный IP при сохранении доверенного друга\n" +
			"- Чистый выход без мусора в трее: закрытие по крестику завершает WarpLink, Apollo и Moonlight (Win32 Job Object + Single-Instance Mutex + отключение системной службы ApolloService в Doctor)",
	},
	{
		Version:     "v0.10.0",
		Title:       "Виртуальный курсор гостя + Мультимониторная трансляция",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.10.0",
		Notes: "- Виртуальный курсор гостя (призрачная указка с ником, волна при клике ЛКМ и лазерный след при зажатии) — видят и хост, и гость, реальная мышь хоста полностью свободна\n" +
			"- Прямой P2P UDP-канал курсора (:8082) внутри AmneziaWG-туннеля (60Hz через GetCursorPos, без системного хука)\n" +
			"- Взаимоисключение «Виртуальный курсор» ↔ «Реальная мышь» в Parsec-панели сайдбара\n" +
			"- Одновременный стрим 2+ мониторов (изолированные инстансы Apollo + отдельные окна Moonlight с раскладкой и авто-мьютом звука на доп. окнах через WASAPI)\n" +
			"- Быстрое переключение мониторов в одном окне (для хоста и гостя, включая клик-сквозной OverlayHUD)",
	},
	{
		Version:     "v0.9.0",
		Title:       "Взрослый продуктовый дизайн (Parsec + Discord + NVIDIA App)",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.9.0",
		Notes: "- Полностью переработанный дизайн на уровне Parsec + Discord + NVIDIA App — убраны авроры, радуги, шиммеры и 3D-наклоны\n" +
			"- Крупные карточки компьютеров 16:9 с живым превью рабочего стола (480×270 JPEG), реальной GPU и разрешением\n" +
			"- Чистый главный экран «Компьютеры» без технических кишок (IP/порты/маршрут убраны в Настройки и Диагностику)\n" +
			"- 248px сайдбар с друзьями в сети, круглыми аватарками и Parsec-панелью прав гостя (иконки геймпада, клавиатуры и мыши)\n" +
			"- Вход по коду в аккуратной модалке + тумблер приватности превью в Настройках",
	},
	{
		Version:     "v0.8.0",
		Title:       "Bento Dashboard & Liquid Glass",
		PublishedAt: "2026-12-26",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.8.0",
		Notes: "- Асимметричный Bento-дашборд 60/40 на главном экране «Кооп» (слева комната и вход по коду, справа живой виджет друзей и здоровье системы)\n" +
			"- Сдержанный Liquid Glass: многослойный blur, тонкий радужный specular-блик по верхней грани при наведении, световой след за курсором\n" +
			"- Плавающий стеклянный Dock слева с отступами от краёв окна\n" +
			"- Увеличен стартовый размер окна до 1140×720 и добавлено каскадное появление карточек",
	},
	{
		Version:     "v0.7.2",
		Title:       "Фирменный логотип WarpLink и анимация запуска (2.5с)",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.7.2",
		Notes: "- Новый фирменный логотип «Warp-Link Monogram W» (градиент Crimson → Indigo → Emerald на обсидиановом squircle)\n" +
			"- Многоразмерная иконка 256/64/48/32/16px + DPI manifest вшиты прямо в warplink-desktop.exe и системный трей\n" +
			"- Кинематографичный splash-экран запуска на 2.5 секунды: SVG pathLength draw-in, GlowEffect, BlurText, ShinyText и layoutId-перелёт в шапку\n" +
			"- Мгновенный пропуск по клику/Esc и тумблер включения в «Опциях»",
	},
	{
		Version:     "v0.7.1",
		Title:       "Фикс верстки карточек и кнопок",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.7.1",
		Notes: "- Исправлены внутренние отступы и layout-классы в GlareCard (кнопка «Создать код комнаты» больше не прилипает к пресетам)\n" +
			"- Зажато магнитное смещение в MagneticButton ([-5, 5]px по X и [-3, 3]px по Y), для w-full кнопок отключено",
	},
	{
		Version:     "v0.7.0",
		Title:       "Виртуальный дисплей SudoVDA и клик-сквозной HUD",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.7.0",
		Notes: "- Управление виртуальным дисплеем SudoVDA (строгий JSON bool в Apollo — без crash-loop #835)\n" +
			"- Перечисление мониторов Windows (EnumDisplayDevicesW) и выбор output_name прямо в лаунчере\n" +
			"- Прозрачный клик-сквозной HUD поверх игры (WS_EX_TRANSPARENT | WS_EX_TOPMOST)\n" +
			"- Интерактивный режим оверлея по настраиваемому хоткею (Ctrl+Shift+O или Shift+Tab): права гостей, быстрый чат, кик",
	},
	{
		Version:     "v0.6.0",
		Title:       "P2P Буфер обмена и Drag & Drop файлов",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.6.0",
		Notes: "- Прямой защищённый P2P HTTP-канал (порт 8081 + туннель AmneziaWG 10.77.0.1:8081) с одноразовым токеном сессии\n" +
			"- Общий буфер обмена: текст и скриншоты PNG с защитой от петли по SHA-256\n" +
			"- Потоковая передача файлов/модов любого размера (чанки 256 КБ) с проверкой SHA-256 и подтверждением приёма",
	},
	{
		Version:     "v0.5.0",
		Title:       "Друзья, Approve/Deny, Паника Ctrl+Alt+Z и Диагност",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.5.0",
		Notes: "- Список друзей (friends.json) с авто-пингом по Radmin IP, «Позвать» и «Постучаться» в 1 клик\n" +
			"- Approve / Deny попап при входе (до туннеля, без 12с таймаута) + галочка «Доверенный друг»\n" +
			"- Глобальный хоткей паники Ctrl+Alt+Z (1x отбирает мышь/клаву, 2x кикает всех)\n" +
			"- Диагност (Doctor): 7 проверок (Radmin, Firewall, Zapret, Apollo, Moonlight.ini, драйверы, аудио) + автофикс",
	},
	{
		Version:     "v0.4.0",
		Title:       "Spatial Obsidian HUD & История релизов",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.4.0",
		Notes: "- Полный редизайн Spatial Obsidian HUD (Raycast + Supabase)\n" +
			"- Локальные шрифты Inter и Geist Mono\n" +
			"- Новые FX-анимации: WebGL2 Aurora, DynamicIsland, ElectricBorder, BorderTrail, GlareCard, DecryptedText, SlidingNumber, MagneticButton, GlassDock\n" +
			"- Кастомные стеклянные дропдауны, очередь тостов и кнопка «Список изменений»\n" +
			"- Декомпозиция фронтенда на модули views/ и modals/ + кнопка сброса токена владельца",
	},
	{
		Version:     "v0.3.2",
		Title:       "MagicUI + Motion анимации",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.3.2",
		Notes: "- Добавлены MotionConfig, плавные переходы вкладок и spring-переключатели\n" +
			"- Обновлена визуальная иерархия карточек Obsidian Craft",
	},
	{
		Version:     "v0.3.0",
		Title:       "Встроенный чат комнаты и локальный ИИ-мост",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.3.0",
		Notes: "- Встроенный чат комнаты с бейджами непрочитанных и поддержкой UTF-8\n" +
			"- Локальный HTTP-мост 127.0.0.1:48299 для ИИ-помощника",
	},
	{
		Version:     "v0.2.2",
		Title:       "Абсолютная мышь и очистка старых хостов",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.2.2",
		Notes: "- Добавлен тумблер «Абсолютная мышь (рабочий стол / ИИ)»\n" +
			"- Автоочистка дублей в portable Moonlight.ini при подключении",
	},
	{
		Version:     "v0.2.0",
		Title:       "Живые права гостей и эхоподавление Discord",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.2.0",
		Notes: "- Переключение прав Геймпад / Клавиатура / Мышь прямо во время стрима\n" +
			"- WASAPI + WinRT эхоподавление для Discord, Vesktop и Telegram",
	},
	{
		Version:     "v0.1.7",
		Title:       "Фиксы аудио, авто-спаривания и вкладок браузера",
		PublishedAt: "2026-12-25",
		ReleaseURL:  "https://github.com/Deks61/warplink/releases/tag/v0.1.7",
		Notes: "- Добавлено --audio-on-host чтобы звук хоста не переключался на Steam Streaming Speakers\n" +
			"- Проверка IsPaired() избавила от всплывающих вкладок /pin в браузере",
	},
}

func (s *WarpLinkService) getGithubAPIBase() string {
	s.mu.RLock()
	base := strings.TrimRight(s.githubAPIBase, "/")
	s.mu.RUnlock()
	if base == "" {
		return defaultGithubAPIBase
	}
	return base
}

func buildEmbeddedChangelog() []ReleaseEntry {
	out := make([]ReleaseEntry, len(embeddedChangelog))
	for i, r := range embeddedChangelog {
		r.IsCurrent = r.Version == AppVersion
		out[i] = r
	}
	return out
}

// GetChangelog fetches the latest releases from GitHub with a 10-minute memory cache
// and falls back to the embedded release history when offline or rate-limited.
func (s *WarpLinkService) GetChangelog() ChangelogResponse {
	s.mu.RLock()
	if len(s.changelogCache) > 0 && time.Since(s.changelogCacheAt) < changelogCacheTTL {
		cached := make([]ReleaseEntry, len(s.changelogCache))
		copy(cached, s.changelogCache)
		src := s.changelogSource
		s.mu.RUnlock()
		for i := range cached {
			cached[i].IsCurrent = cached[i].Version == AppVersion
		}
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         src,
			Releases:       cached,
		}
	}
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/repos/%s/releases?per_page=15", s.getGithubAPIBase(), githubUpdateRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         "embedded",
			Releases:       buildEmbeddedChangelog(),
			Error:          err.Error(),
		}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WarpLink/"+AppVersion)

	cli := &http.Client{Timeout: 8 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         "embedded",
			Releases:       buildEmbeddedChangelog(),
			Error:          fmt.Sprintf("оффлайн-режим: %v", err),
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         "embedded",
			Releases:       buildEmbeddedChangelog(),
			Error:          fmt.Sprintf("GitHub API вернул HTTP %d", resp.StatusCode),
		}
	}

	var raw []struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		HTMLURL     string `json:"html_url"`
		Draft       bool   `json:"draft"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         "embedded",
			Releases:       buildEmbeddedChangelog(),
			Error:          err.Error(),
		}
	}

	entries := make([]ReleaseEntry, 0, len(raw))
	for _, r := range raw {
		if r.Draft || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		title := strings.TrimSpace(r.Name)
		if title == "" {
			title = "WarpLink " + r.TagName
		}
		published := r.PublishedAt
		if len(published) >= 10 {
			published = published[:10]
		}
		entries = append(entries, ReleaseEntry{
			Version:     r.TagName,
			Title:       title,
			Notes:       strings.TrimSpace(r.Body),
			PublishedAt: published,
			ReleaseURL:  r.HTMLURL,
			IsCurrent:   r.TagName == AppVersion,
		})
	}
	if len(entries) == 0 {
		return ChangelogResponse{
			CurrentVersion: AppVersion,
			Source:         "embedded",
			Releases:       buildEmbeddedChangelog(),
		}
	}

	s.mu.Lock()
	s.changelogCache = make([]ReleaseEntry, len(entries))
	copy(s.changelogCache, entries)
	s.changelogSource = "github"
	s.changelogCacheAt = time.Now()
	s.mu.Unlock()

	return ChangelogResponse{
		CurrentVersion: AppVersion,
		Source:         "github",
		Releases:       entries,
	}
}

// CleanupOldExecutable removes leftover .old binary from a previous self-update.
func CleanupOldExecutable() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(exe + ".old")
	_ = os.Remove(exe + ".new")
}

func (s *WarpLinkService) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{
		CurrentVersion: AppVersion,
		LatestVersion:  AppVersion,
	}

	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/repos/%s/releases/latest", s.getGithubAPIBase(), githubUpdateRepo), nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WarpLink/"+AppVersion)

	cli := &http.Client{Timeout: 10 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return info, fmt.Errorf("не удалось проверить обновления: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("GitHub API вернул HTTP %d", resp.StatusCode)
	}

	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return info, err
	}

	info.LatestVersion = rel.TagName
	info.ReleaseURL = rel.HTMLURL
	info.Notes = rel.Body
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "warplink-desktop.exe") {
			info.DownloadURL = a.BrowserDownloadURL
			break
		}
	}
	if rel.TagName != "" && rel.TagName != AppVersion && info.DownloadURL != "" {
		info.Available = true
	}
	return info, nil
}

// ApplyUpdate downloads the latest warplink-desktop.exe, atomically swaps it in place
// using Windows rename semantics (cur -> cur.old, new -> cur), relaunches it, and exits.
func (s *WarpLinkService) ApplyUpdate() error {
	info, err := s.CheckUpdate()
	if err != nil {
		return err
	}
	if !info.Available || info.DownloadURL == "" {
		return fmt.Errorf("у тебя уже последняя версия (%s)", AppVersion)
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("не удалось определить путь к exe: %w", err)
	}
	newPath := exePath + ".new"
	oldPath := exePath + ".old"

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   5,
		Message:   fmt.Sprintf("Скачивание WarpLink %s...", info.LatestVersion),
	})

	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.DownloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "WarpLink/"+AppVersion)

	cli := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка загрузки обновления: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервер вернул HTTP %d при загрузке", resp.StatusCode)
	}

	out, err := os.Create(newPath)
	if err != nil {
		return fmt.Errorf("не удалось создать %s: %w", newPath, err)
	}

	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastPct := -1
	var header [2]byte
	headerRead := false

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if !headerRead && n >= 2 {
				header[0], header[1] = buf[0], buf[1]
				headerRead = true
			}
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				_ = os.Remove(newPath)
				return werr
			}
			written += int64(n)
			if total > 0 {
				pct := 5 + int((written*85)/total)
				if pct != lastPct {
					lastPct = pct
					s.emitEvent("setup:progress", SetupProgressEvent{
						Component: "updater",
						Percent:   pct,
						Message:   fmt.Sprintf("Обновление %s: %.1f / %.1f МБ", info.LatestVersion, float64(written)/(1024*1024), float64(total)/(1024*1024)),
					})
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			_ = os.Remove(newPath)
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(newPath)
		return err
	}

	// Validate Windows PE ("MZ") magic and minimum size (> 1 MB).
	if written < 1024*1024 || header[0] != 'M' || header[1] != 'Z' {
		_ = os.Remove(newPath)
		return fmt.Errorf("скачанный файл повреждён (размер %d байт)", written)
	}

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   95,
		Message:   "Применение обновления и перезапуск...",
	})

	// Stop child processes cleanly before swapping exe.
	s.DisconnectClient()
	s.StopHosting()
	s.StopLocalServer()

	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("не удалось заменить текущий exe: %w", err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		// Rollback if swap failed.
		_ = os.Rename(oldPath, exePath)
		return fmt.Errorf("ошибка установки нового exe: %w", err)
	}

	s.emitEvent("setup:progress", SetupProgressEvent{
		Component: "updater",
		Percent:   100,
		Message:   "Перезапуск WarpLink " + info.LatestVersion + "...",
	})

	cmd := exec.Command(exePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("обновление установлено, но не удалось перезапустить: %w", err)
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}()
	return nil
}
