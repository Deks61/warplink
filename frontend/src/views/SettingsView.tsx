import { useEffect, useState } from 'react';
import { CheckCircle2, Copy, Download, RefreshCw, Save, Terminal, Wifi, XCircle } from 'lucide-react';
import { AppAPI, hasWailsRuntime } from '../api';
import type { AppSnapshot, DisplayInfo, SettingsDTO } from '../types';
import { CustomSelect, Field, SectionTitle, ToggleRow } from '../components/ui';

interface SettingsViewProps {
  snap: AppSnapshot;
  draft: SettingsDTO;
  setDraft: (next: SettingsDTO) => void;
  busy: string | null;
  onSave: () => void;
  onTestPing: () => void;
  onCopyToken: () => void;
  onRegenerateToken: () => void;
  onToggleLogs: () => void;
  onInstallMoonlight: () => void;
  onInstallApollo: () => void;
  onInstallSunshine: () => void;
}

const QUICK_PRESETS = [
  { id: 'esports', label: '1080p · 120 FPS', resolution: '1920x1080', fps: 120, bitrate_kbps: 35000 },
  { id: 'crisp', label: '1440p · 60 FPS', resolution: '2560x1440', fps: 60, bitrate_kbps: 40000 },
  { id: 'eco', label: '720p · 60 FPS', resolution: '1280x720', fps: 60, bitrate_kbps: 12000 },
];

export function SettingsView({
  snap,
  draft,
  setDraft,
  busy,
  onSave,
  onTestPing,
  onCopyToken,
  onRegenerateToken,
  onToggleLogs,
  onInstallMoonlight,
  onInstallApollo,
  onInstallSunshine,
}: SettingsViewProps) {
  const [displays, setDisplays] = useState<DisplayInfo[]>([]);
  const [selectedDisplay, setSelectedDisplay] = useState('');
  const [hudVisible, setHudVisible] = useState(false);
  const [splashEnabled, setSplashEnabled] = useState(() => {
    try {
      return window.localStorage.getItem('warplink_skip_splash') !== '1';
    } catch {
      return true;
    }
  });

  useEffect(() => {
    if (!hasWailsRuntime()) return;
    AppAPI.listDisplays()
      .then((list) => {
        if (Array.isArray(list) && list.length > 0) {
          setDisplays(list);
          const primary = list.find((d) => d.primary) || list[0];
          setSelectedDisplay(primary.id);
        }
      })
      .catch(() => {});
  }, []);

  const updateStream = <K extends keyof SettingsDTO['stream']>(k: K, v: SettingsDTO['stream'][K]) => {
    setDraft({ ...draft, stream: { ...draft.stream, [k]: v } });
  };

  const rt = snap.runtime;

  return (
    <div className="max-w-[820px] mx-auto space-y-6 pb-4">
      <SectionTitle
        title="Настройки"
        desc="Приватность, качество стрима, звук, игровой оверлей и компоненты"
        right={
          <button
            type="button"
            disabled={busy === 'save'}
            onClick={onSave}
            className="btn-primary h-10 px-5 rounded-xl text-[14px] font-semibold flex items-center gap-2"
          >
            <Save className="w-4 h-4" />
            {busy === 'save' ? 'Сохранение...' : 'Сохранить'}
          </button>
        }
      />

      {/* General & Privacy */}
      <div className="panel-card rounded-2xl px-5 py-2 divide-y divide-white/[0.06]">
        <ToggleRow
          label="Живое превью экрана для друзей"
          desc="Показывать миниатюру рабочего стола 16:9 на карточке твоего ПК"
          checked={draft.share_preview}
          onChange={(v) => setDraft({ ...draft, share_preview: v })}
        />
        <ToggleRow
          label="Не передавать звук Discord и Telegram"
          desc="Друзья слышат только игру и систему — без собственного эха"
          checked={draft.echo_cancel_discord}
          onChange={(v) => setDraft({ ...draft, echo_cancel_discord: v })}
        />
        <ToggleRow
          label="Анимация логотипа при запуске (2.5с)"
          desc="Плавный экран приветствия при старте WarpLink"
          checked={splashEnabled}
          onChange={(v) => {
            setSplashEnabled(v);
            try {
              window.localStorage.setItem('warplink_skip_splash', v ? '0' : '1');
            } catch {
              /* ignore */
            }
          }}
        />
      </div>

      {/* Stream Quality */}
      <div className="panel-card rounded-2xl p-5 space-y-5">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="text-[16px] font-semibold text-white">Качество стрима</div>
          <div className="flex items-center gap-1.5 flex-wrap">
            {QUICK_PRESETS.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() =>
                  setDraft({
                    ...draft,
                    stream: {
                      ...draft.stream,
                      resolution: p.resolution,
                      fps: p.fps,
                      bitrate_kbps: p.bitrate_kbps,
                    },
                  })
                }
                className="btn-secondary h-8 px-3 rounded-lg text-[12.5px] font-medium"
              >
                {p.label}
              </button>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <Field label="Разрешение">
            <CustomSelect
              value={draft.stream.resolution}
              onChange={(v) => updateStream('resolution', v)}
              options={[
                { value: '1280x720', label: '1280×720 (HD)' },
                { value: '1920x1080', label: '1920×1080 (Full HD)' },
                { value: '2560x1440', label: '2560×1440 (2K)' },
                { value: '3840x2160', label: '3840×2160 (4K)' },
              ]}
            />
          </Field>

          <Field label="Частота кадров">
            <CustomSelect
              value={draft.stream.fps}
              onChange={(v) => updateStream('fps', Number(v))}
              options={[
                { value: 30, label: '30 FPS' },
                { value: 60, label: '60 FPS' },
                { value: 90, label: '90 FPS' },
                { value: 120, label: '120 FPS' },
                { value: 144, label: '144 FPS' },
              ]}
            />
          </Field>

          <Field label="Битрейт (Kbps)">
            <input
              type="number"
              value={draft.stream.bitrate_kbps}
              onChange={(e) => updateStream('bitrate_kbps', Number(e.target.value) || 25000)}
              className="w-full input-field h-10 rounded-xl px-3.5 text-[14px] font-mono"
            />
          </Field>

          <Field label="Видеокодек">
            <CustomSelect
              value={draft.stream.video_codec}
              onChange={(v) => updateStream('video_codec', v)}
              options={[
                { value: 'auto', label: 'Авто' },
                { value: 'H.264', label: 'H.264' },
                { value: 'HEVC', label: 'HEVC (H.265)' },
                { value: 'AV1', label: 'AV1' },
              ]}
            />
          </Field>

          <Field label="Режим окна">
            <CustomSelect
              value={draft.stream.display_mode}
              onChange={(v) => updateStream('display_mode', v)}
              options={[
                { value: 'borderless', label: 'Без рамки' },
                { value: 'fullscreen', label: 'Полный экран' },
                { value: 'windowed', label: 'В окне' },
              ]}
            />
          </Field>

          <Field label="Хоткей оверлея (HUD)">
            <CustomSelect
              value={draft.overlay_hotkey || 'ctrl+shift+o'}
              onChange={(v) => setDraft({ ...draft, overlay_hotkey: v })}
              options={[
                { value: 'ctrl+shift+o', label: 'Ctrl + Shift + O' },
                { value: 'shift+tab', label: 'Shift + Tab' },
              ]}
            />
          </Field>
        </div>

        <div className="divide-y divide-white/[0.06] pt-1">
          <ToggleRow
            label="Мульти-геймпад"
            desc="Поддержка нескольких виртуальных контроллеров для локального коопа"
            checked={draft.stream.multi_controller}
            onChange={(v) => updateStream('multi_controller', v)}
          />
          <ToggleRow
            label="Абсолютная мышь (рабочий стол)"
            desc="Прямое позиционирование курсора 1:1"
            checked={draft.stream.absolute_mouse}
            onChange={(v) => updateStream('absolute_mouse', v)}
          />
          <ToggleRow
            label="Статистика FPS Moonlight"
            desc="Оверлей задержки и потерь пакетов поверх видео"
            checked={draft.stream.performance_overlay}
            onChange={(v) => updateStream('performance_overlay', v)}
          />
          <ToggleRow
            label="HDR"
            desc="Расширенный динамический диапазон"
            checked={draft.stream.hdr}
            onChange={(v) => updateStream('hdr', v)}
          />
          <ToggleRow
            label="Сворачивать в трей при закрытии"
            desc="Если выключено — крестик полностью закрывает WarpLink, Apollo и Moonlight"
            checked={Boolean(draft.minimize_to_tray)}
            onChange={(v) => setDraft({ ...draft, minimize_to_tray: v })}
          />
        </div>
      </div>

      {/* Display, SudoVDA & Overlay HUD */}
      <div className="panel-card rounded-2xl p-5 space-y-4">
        <div className="text-[16px] font-semibold text-white">Монитор, виртуальный экран и оверлей</div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 items-end">
          <Field label="Монитор для трансляции">
            <CustomSelect
              value={selectedDisplay || 'default'}
              onChange={(v) => setSelectedDisplay(v === 'default' ? '' : v)}
              options={[
                { value: 'default', label: 'Основной монитор' },
                ...displays.map((d) => ({
                  value: d.id,
                  label: `${d.name}${d.primary ? ' ★' : ''}`,
                })),
              ]}
            />
          </Field>
          <div className="flex gap-2">
            <button
              type="button"
              onClick={() => void AppAPI.setHostDisplay(selectedDisplay)}
              className="btn-secondary h-10 px-4 rounded-xl text-[13.5px] font-medium"
            >
              Применить монитор
            </button>
            <button
              type="button"
              onClick={() => {
                const next = !hudVisible;
                setHudVisible(next);
                void AppAPI.setOverlayVisible(next);
              }}
              className={hudVisible ? 'btn-live h-10 px-4 rounded-xl text-[13.5px] font-semibold' : 'btn-secondary h-10 px-4 rounded-xl text-[13.5px] font-medium'}
            >
              {hudVisible ? 'Скрыть HUD' : 'Показать HUD'}
            </button>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => void AppAPI.setVirtualDisplayMode(true, false)}
            className="btn-secondary h-9 px-3.5 rounded-lg text-[13px] font-medium"
          >
            Включить виртуальный экран (SudoVDA)
          </button>
          <button
            type="button"
            onClick={() => void AppAPI.setVirtualDisplayMode(false, false)}
            className="btn-secondary h-9 px-3.5 rounded-lg text-[13px] font-medium"
          >
            Выключить SudoVDA
          </button>
        </div>
      </div>

      {/* Engine Components (Moonlight / Apollo / Sunshine) */}
      <div className="panel-card rounded-2xl p-5 space-y-3">
        <div className="text-[16px] font-semibold text-white">Компоненты стриминга</div>
        <div className="divide-y divide-white/[0.06]">
          {[
            { name: 'Moonlight Portable', ok: rt.moonlight_installed, key: 'moonlight', onClick: onInstallMoonlight },
            { name: 'Apollo Host', ok: rt.apollo_installed, key: 'apollo', onClick: onInstallApollo },
            { name: 'Sunshine Portable', ok: rt.sunshine_installed, key: 'sunshine', onClick: onInstallSunshine },
          ].map((item) => (
            <div key={item.key} className="py-3 flex items-center justify-between gap-4">
              <div className="flex items-center gap-2.5 text-[14px]">
                {item.ok ? (
                  <CheckCircle2 className="w-4 h-4 text-[#46C46E]" />
                ) : (
                  <XCircle className="w-4 h-4 text-ash" />
                )}
                <span className="font-medium text-ink">{item.name}</span>
              </div>
              <button
                type="button"
                disabled={busy === item.key}
                onClick={item.onClick}
                className="btn-secondary h-8 px-3 rounded-lg text-[12.5px] font-medium flex items-center gap-1.5"
              >
                <Download className="w-3.5 h-3.5" />
                {busy === item.key ? 'Установка...' : item.ok ? 'Переустановить' : 'Установить'}
              </button>
            </div>
          ))}
        </div>
      </div>

      {/* Advanced Technical Details (tucked away cleanly!) */}
      <details className="panel-card rounded-2xl p-5">
        <summary className="cursor-pointer text-[14.5px] font-medium text-body hover:text-white select-none">
          Расширенные параметры сети и отладка (для профи)
        </summary>
        <div className="mt-5 space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label="Имя этого ПК">
              <input
                value={draft.device_name}
                onChange={(e) => setDraft({ ...draft, device_name: e.target.value })}
                className="w-full input-field h-10 rounded-xl px-3.5 text-[14px]"
              />
            </Field>
            <Field label="Порт хоста Apollo (по умолчанию 48200)">
              <input
                type="number"
                value={draft.host_base_port}
                onChange={(e) => setDraft({ ...draft, host_base_port: Number(e.target.value) || 48200 })}
                className="w-full input-field h-10 rounded-xl px-3.5 text-[14px] font-mono"
              />
            </Field>
          </div>

          <Field label="Адрес сервера сигналинга">
            <div className="flex gap-2">
              <input
                value={draft.server_url}
                onChange={(e) => setDraft({ ...draft, server_url: e.target.value })}
                className="flex-1 input-field h-10 rounded-xl px-3.5 text-[13.5px] font-mono"
              />
              <button
                type="button"
                disabled={busy === 'ping'}
                onClick={onTestPing}
                className="btn-secondary h-10 px-4 rounded-xl text-[13px] font-medium flex items-center gap-1.5"
              >
                <Wifi className="w-4 h-4" />
                Пинг
              </button>
            </div>
          </Field>

          <Field label="Токен владельца (для связки своих ПК)">
            <div className="flex gap-2">
              <input
                readOnly
                value={draft.owner_token}
                className="flex-1 input-field h-10 rounded-xl px-3.5 text-[13px] font-mono text-mute"
              />
              <button
                type="button"
                onClick={onCopyToken}
                className="btn-secondary h-10 px-3 rounded-xl"
                title="Копировать"
              >
                <Copy className="w-4 h-4" />
              </button>
              <button
                type="button"
                disabled={busy === 'regen'}
                onClick={onRegenerateToken}
                className="btn-secondary h-10 px-3 rounded-xl"
                title="Сбросить токен"
              >
                <RefreshCw className={`w-4 h-4 ${busy === 'regen' ? 'animate-spin' : ''}`} />
              </button>
            </div>
          </Field>

          <ToggleRow
            label="Принудительный релей"
            desc="Отключает P2P hole-punching и пускает трафик через сервер-релей"
            checked={draft.prefer_relay}
            onChange={(v) => setDraft({ ...draft, prefer_relay: v })}
          />

          <div className="flex items-center justify-between pt-2 border-t border-white/[0.06] text-[12.5px] font-mono text-ash">
            <span>
              Узел: {snap.local_server.running ? snap.local_server.public_ip : 'выкл.'} • Паника: Ctrl+Alt+Z
            </span>
            <button
              type="button"
              onClick={onToggleLogs}
              className="btn-secondary h-8 px-3 rounded-lg text-[12px] font-sans flex items-center gap-1.5"
            >
              <Terminal className="w-3.5 h-3.5" />
              Журнал событий
            </button>
          </div>
        </div>
      </details>
    </div>
  );
}
