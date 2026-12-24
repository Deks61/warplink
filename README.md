# WarpLink

Лёгкий десктопный аналог **Parsec** для Windows (Go + Wails v3 + React), работающий поверх **Apollo / Sunshine + Moonlight** и встроенного userspace-туннеля **AmneziaWG (`netstack`)** без зависимости от зарубежных облаков.

- **Без VPS (через Radmin VPN / LAN)**: встроенный сервер поднимается в один клик прямо внутри приложения, сам находит IP Radmin VPN (`26.x.x.x`) и генерирует одну строчку-приглашение (`26.x.x.x#749-281`).
- **Своя VPS (опционально)**: `P2P Direct` с автоматическим фоллбэком на `UDP Relay` и `WSS Relay` + обфускация AmneziaWG.
- **Zero-Touch спаривание**: автоматическое сопряжение Moonlight без ручного ввода PIN-кода и права доступа по клиенту в Apollo (*Только просмотр* / *Кооп-геймпад* / *Полный контроль*).

---

## Скачать

Забери готовый **`warplink-desktop.exe`** на странице [**Releases → Latest**](https://github.com/Deks61/warplink/releases/latest).

---

## Быстрый старт с Radmin VPN (без VPS и настроек)

### 1. Кто показывает экран (Хост)
1. Зайдите с другом в одну сеть **Radmin VPN**.
2. Запусти `warplink-desktop.exe` → вкладка **Рантайм** (стрелка вниз слева) → установи **Apollo** *(рекомендуется, даёт права «другу только геймпад»)* или **Sunshine Portable** *(без прав админа)*.
3. Вкладка **Кооп** (человечки слева) → выбери права → нажми **Создать код комнаты**.
   - Если появится окно Брандмауэра Windows — нажми **Разрешить доступ**.
4. Нажми **Копировать для друга** и отправь другу готовую строчку вида `26.142.15.88#749-281`.

### 2. Кто подключается (Друг)
1. Зайди в ту же сеть **Radmin VPN** и запусти `warplink-desktop.exe`.
2. Вкладка **Рантайм** (стрелка вниз слева) → напротив **Moonlight-qt Portable** нажми **Скачать** *(делается один раз)*.
3. Вкладка **Кооп** (человечки слева) → вставь строчку от друга (`26.x.x.x#749-281`) → нажми **Войти**.

> Чтобы поменяться местами — просто повторите наоборот: `warplink-desktop.exe` работает и как хост, и как клиент.

---

## Деплой своего VPS-сервера (опционально)

Если нужен доступ через интернет без Radmin VPN, подними `warplink-server` на любой Linux VPS (открой `80/TCP`, `443/TCP`, `51820/UDP`):

```bash
export WARPLINK_PUBLIC_HOST=warplink.yourdomain.com
export WARPLINK_AUTH_SECRET=$(openssl rand -hex 32)
docker compose -f deploy/docker-compose.yml up -d --build
```

Или без Docker, скачав `warplink-server-linux-amd64` из Releases:

```bash
chmod +x warplink-server-linux-amd64
./warplink-server-linux-amd64 -http :8080 -udp :51820 -public-host YOUR_VPS_IP -public-udp-port 51820 -public-scheme ws
```

Затем в приложении: **Настройки → Адрес сервера сигналинга** → `wss://warplink.yourdomain.com/ws` (или `ws://YOUR_VPS_IP:8080/ws`).
