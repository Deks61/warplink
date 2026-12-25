import { useEffect, useState } from 'react';
import { Copy, Layers, Monitor, Save, Sparkles, Wifi } from 'lucide-react';
import { AppAPI, hasWailsRuntime } from '../api';
import type { DisplayInfo, SettingsDTO } from '../types';
import { GlareCard, MagneticButton } from '../components/fx';
import { CustomSelect, Field, SectionTitle, ToggleRow } from '../components/ui';

interface SettingsViewProps {
  draft: SettingsDTO;
  setDraft: (next: SettingsDTO) => void;
  busy: string | null;
  onSave: () => void;
  onTestPing: () => void;
  onCopyToken: () => void;
}

const QUICK_PRESETS = [
  { id: 'esports', label: 'Киберспорт 1080p120', resolution: '1920x1080', fps: 120, bitrate_kbps: 35000 },
  { id: 'crisp', label: 'Чёткий 1440p60', resolution: '2560x1440', fps: 60, bitrate_kbps: 40000 },
  { id: 'eco', label: 'Эконом 720p60', resolution: '1280x720', fps: 60, bitrate_kbps: 12000 },
];

export function SettingsView({
  draft,
  setDraft,
  busy,
  onSave,
  onTestPing,
  onCopyToken,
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

  return (
    <div className="space-y-5">
      <SectionTitle
        eyebrow="Configuration"
        title="Опции"
        desc="Сеть, сигналинг и параметры стрима Moonlight с кастомными контролами."
      />

      {/* Network & Signaling */}
      <GlareCard tilt={false} className="p-5 space-y-4">
        <div className="text-sm font-semibold text-ink">Сеть и сервер сигналинга</div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <Field label="Имя этого ПК">
            <input
              value={draft.device_name}
              onChange={(e) => setDraft({ ...draft, device_name: e.target.value })}
              className="w-full input-field rounded-lg px-3 py-2 text-xs font-mono"
            />
          </Field>
          <Field label="Базовый порт Apollo (по умолч. 48200)">
            <input
              type="number"
              value={draft.host_base_port}
              onChange={(e) => setDraft({ ...draft, host_base_port: Number(e.target.value) || 48200 })}
              className="w-full input-field rounded-lg px-3 py-2 text-xs font-mono"
            />
          </Field>
        </div>

        <Field label="Адрес сервера сигналинга (WS / WSS)">
          <div className="flex gap-2">
            <input
              value={draft.server_url}
              onChange={(e) => setDraft({ ...draft, server_url: e.target.value })}
              className="flex-1 input-field rounded-lg px-3 py-2 text-xs font-mono"
            />
            <MagneticButton variant="ghost" onClick={onTestPing} disabled={busy === 'ping'} className="px-3.5 py-2 text-xs">
              <Wifi className="w-3.5 h-3.5" />
              Пинг
            </MagneticButton>
          </div>
        </Field>

        <Field label="Токен владельца">
          <div className="flex gap-2">
            <input
              readOnly
              value={draft.owner_token}
              className="flex-1 input-field rounded-lg px-3 py-2 text-xs font-mono text-body"
            />
            <button
              type="button"
              onClick={onCopyToken}
              className="px-3 rounded-lg bg-elevated hover:bg-white/10 border border-hairline text-body hover:text-ink transition-colors"
            >
              <Copy className="w-3.5 h-3.5" />
            </button>
          </div>
        </Field>

        <ToggleRow
          label="Принудительный релей (обход жёсткого NAT/DPI)"
          desc="Отключает P2P hole-punching и пускает трафик сразу через VPS-релей"
          checked={draft.prefer_relay}
          onChange={(v) => setDraft({ ...draft, prefer_relay: v })}
          accent="indigo"
        />
      </GlareCard>

      {/* Stream Quality */}
      <GlareCard tilt={false} className="p-5 space-y-4">
        <div className="flex items-center justify-between gap-3 flex-wrap">
          <div className="text-sm font-semibold text-ink">Качество стрима (Moonlight)</div>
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
                className="px-2.5 py-1 rounded-full text-[10.5px] font-mono bg-void hover:bg-emerald/15 border border-hairline hover:border-emerald/40 text-mute hover:text-emerald flex items-center gap-1 transition-colors"
              >
                <Sparkles className="w-2.5 h-2.5" />
                {p.label}
              </button>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3.5">
          <Field label="Разрешение">
            <CustomSelect
              value={draft.stream.resolution}
              onChange={(v) => updateStream('resolution', v)}
              options={[
                { value: '1280x720', label: '1280×720 (HD)' },
                { value: '1920x1080', label: '1920×1080 (FHD)' },
                { value: '2560x1440', label: '2560×1440 (2K)' },
                { value: '3840x2160', label: '3840×2160 (4K)' },
              ]}
            />
          </Field>

          <Field label="FPS">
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
              className="w-full input-field rounded-lg px-3 py-2 text-xs font-mono"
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

          <Field label="Движок хоста">
            <CustomSelect
              value={draft.host_engine_mode}
              onChange={(v) => setDraft({ ...draft, host_engine_mode: v })}
              options={[
                { value: 'auto', label: 'Авто (Apollo → Sunshine)' },
                { value: 'apollo', label: 'Только Apollo' },
                { value: 'sunshine', label: 'Только Sunshine' },
              ]}
            />
          </Field>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 pt-1">
          <ToggleRow
            label="Мульти-геймпад"
            desc="Несколько виртуальных контроллеров"
            checked={draft.stream.multi_controller}
            onChange={(v) => updateStream('multi_controller', v)}
          />
          <ToggleRow
            label="Абсолютная мышь (рабочий стол / ИИ)"
            desc="Прямые координаты курсора 1:1"
            checked={draft.stream.absolute_mouse}
            onChange={(v) => updateStream('absolute_mouse', v)}
          />
          <ToggleRow
            label="Оверлей FPS Moonlight"
            desc="Статистика кадров и задержки"
            checked={draft.stream.performance_overlay}
            onChange={(v) => updateStream('performance_overlay', v)}
          />
          <ToggleRow
            label="HDR"
            desc="Расширенный динамический диапазон"
            checked={draft.stream.hdr}
            onChange={(v) => updateStream('hdr', v)}
          />
        </div>
      </GlareCard>

      {/* SudoVDA Virtual Display & Game HUD Overlay */}
      <GlareCard tilt={false} className="p-5 space-y-4">
        <div className="text-sm font-semibold text-ink flex items-center gap-2">
          <Monitor className="w-4 h-4 text-emerald" />
          Монитор, виртуальный дисплей (SudoVDA) и игровой HUD
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <Field label="Хоткей интерактивного HUD">
            <CustomSelect
              value={draft.overlay_hotkey || 'ctrl+shift+o'}
              onChange={(v) => setDraft({ ...draft, overlay_hotkey: v })}
              options={[
                { value: 'ctrl+shift+o', label: 'Ctrl + Shift + O (не мешает Steam)' },
                { value: 'shift+tab', label: 'Shift + Tab (как в Steam)' },
              ]}
            />
          </Field>
          <Field label="Монитор хоста (Apollo output_name)">
            <div className="flex gap-2">
              <CustomSelect
                className="flex-1"
                value={selectedDisplay || 'default'}
                onChange={(v) => setSelectedDisplay(v === 'default' ? '' : v)}
                options={[
                  { value: 'default', label: 'По умолчанию' },
                  ...displays.map((d) => ({
                    value: d.id,
                    label: `${d.name}${d.primary ? ' ★' : ''}${d.resolution ? ` (${d.resolution})` : ''}`,
                  })),
                ]}
              />
              <MagneticButton
                variant="ghost"
                onClick={() => void AppAPI.setHostDisplay(selectedDisplay)}
                className="px-3 text-xs shrink-0"
              >
                Применить
              </MagneticButton>
            </div>
          </Field>
        </div>
        <div className="flex flex-wrap gap-2">
          <MagneticButton
            variant="ghost"
            onClick={() => void AppAPI.setVirtualDisplayMode(true, false)}
            className="px-3.5 py-2 text-xs"
          >
            <Layers className="w-3.5 h-3.5 text-emerald" />
            Включить виртуальный экран (SudoVDA)
          </MagneticButton>
          <MagneticButton
            variant="ghost"
            onClick={() => void AppAPI.setVirtualDisplayMode(false, false)}
            className="px-3.5 py-2 text-xs"
          >
            Выключить SudoVDA
          </MagneticButton>
          <MagneticButton
            variant={hudVisible ? 'crimson' : 'indigo'}
            onClick={() => {
              const next = !hudVisible;
              setHudVisible(next);
              void AppAPI.setOverlayVisible(next);
            }}
            className="px-3.5 py-2 text-xs"
          >
            {hudVisible ? 'Скрыть игровой HUD' : 'Показать игровой HUD'}
          </MagneticButton>
        </div>
        <ToggleRow
          label="Анимация логотипа при запуске (2.5с)"
          desc="Красивый splash-экран с отрисовкой Warp-Link W, свечением и перелётом в шапку"
          checked={splashEnabled}
          onChange={(v) => {
            setSplashEnabled(v);
            try {
              window.localStorage.setItem('warplink_skip_splash', v ? '0' : '1');
            } catch {
              /* ignore */
            }
          }}
          accent="emerald"
        />
      </GlareCard>

      <div className="flex justify-end">
        <MagneticButton variant="emerald" disabled={busy === 'save'} onClick={onSave} className="px-6 py-2.5 text-xs">
          <Save className="w-4 h-4" />
          {busy === 'save' ? 'Сохраняю...' : 'Сохранить настройки'}
        </MagneticButton>
      </div>
    </div>
  );
}
