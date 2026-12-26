export type PermissionPreset = 'view_only' | 'coop_gamepad' | 'full_control';

export type RouteMode = 'connecting' | 'p2p_direct' | 'udp_relay' | 'wss_relay' | 'offline';

export interface HostInfo {
  device_id: string;
  device_name: string;
  gpu?: string;
  online: boolean;
  host_ready: boolean;
  host_base_port: number;
  engine_name?: string;
}

export interface GuestPermissions {
  gamepad: boolean;
  keyboard: boolean;
  mouse: boolean;
  virtual_cursor: boolean;
  virtual_cursor_click: boolean;
}

export interface EchoCancelStatus {
  enabled: boolean;
  active: boolean;
  available: boolean;
  real_device_name?: string;
  virtual_device_name?: string;
  pinned_apps?: string[];
  leak_apps?: string[];
  error?: string;
}

export interface GuestInfo {
  session_id: number;
  client_id: string;
  client_name: string;
  preset: PermissionPreset;
  perms: GuestPermissions;
  can_edit_perms: boolean;
  route_mode: RouteMode;
  rtt_ms: number;
  via_radmin?: boolean;
  tx_mbps: number;
  rx_mbps: number;
  paired: boolean;
  client_uuid?: string;
  cursor_color?: string;
}

export interface RoomState {
  active: boolean;
  room_code: string;
  invite_string: string;
  preset: PermissionPreset;
  expires_at: number;
  guests: GuestInfo[];
}

export interface LocalServerStatus {
  running: boolean;
  public_ip: string;
  is_radmin: boolean;
  share_url: string;
  error?: string;
}

export interface ClientSessionState {
  active: boolean;
  session_id: number;
  stage: 'idle' | 'waiting_approval' | 'connecting_tunnel' | 'pairing' | 'streaming' | 'error';
  host_name: string;
  room_code?: string;
  local_proxy_ip: string;
  route_mode: RouteMode;
  rtt_ms: number;
  via_radmin?: boolean;
  tx_mbps: number;
  rx_mbps: number;
  error?: string;
}

export interface RuntimeStatus {
  moonlight_installed: boolean;
  moonlight_path: string;
  apollo_installed: boolean;
  apollo_path: string;
  sunshine_installed: boolean;
  sunshine_path: string;
  active_host_engine: string;
  active_host_path: string;
  vigembus_installed: boolean;
  sudovda_installed: boolean;
  runtime_dir: string;
}

export interface StreamPreset {
  resolution: string;
  fps: number;
  bitrate_kbps: number;
  video_codec: string;
  display_mode: string;
  audio_config: string;
  multi_controller: boolean;
  performance_overlay: boolean;
  absolute_mouse: boolean;
  hdr: boolean;
}

export interface SettingsDTO {
  device_id: string;
  device_name: string;
  owner_token: string;
  server_url: string;
  host_base_port: number;
  host_engine_mode: string;
  host_app_name: string;
  prefer_relay: boolean;
  echo_cancel_discord: boolean;
  share_preview: boolean;
  minimize_to_tray: boolean;
  overlay_hotkey?: string;
  stream: StreamPreset;
}

export interface DisplayInfo {
  id: string;
  index?: number;
  name: string;
  gpu?: string;
  primary: boolean;
  width?: number;
  height?: number;
  pos_x?: number;
  pos_y?: number;
  refresh_hz?: number;
  resolution: string;
}

export interface DisplayStreamSpec {
  display_id: string;
  index: number;
  name: string;
  base_port: number;
  width: number;
  height: number;
  pos_x: number;
  pos_y: number;
  primary: boolean;
  has_audio: boolean;
}

export interface ServerStatus {
  connected: boolean;
  server_url: string;
  ping_ms: number;
  error?: string;
}

export interface SetupProgressEvent {
  component: string;
  percent: number;
  message: string;
}

export interface LogEntry {
  ts: string;
  level: 'info' | 'warn' | 'error';
  message: string;
}

export interface ChatMessage {
  id: number;
  session_id?: number;
  room_code?: string;
  sender_id?: string;
  sender_name: string;
  text: string;
  is_ai?: boolean;
  ts: number;
}

export interface UpdateInfo {
  current_version: string;
  latest_version: string;
  available: boolean;
  download_url: string;
  release_url: string;
  notes: string;
}

export interface ReleaseEntry {
  version: string;
  title: string;
  notes: string;
  published_at: string;
  release_url: string;
  is_current: boolean;
}

export interface ChangelogResponse {
  current_version: string;
  source: 'github' | 'embedded';
  releases: ReleaseEntry[];
  error?: string;
}

export interface Friend {
  id: string;
  device_id?: string;
  name: string;
  radmin_ip: string;
  trusted: boolean;
  default_preset: PermissionPreset;
  added_at: number;
  last_seen?: number;
}

export interface FriendLiveStatus extends Friend {
  online: boolean;
  rtt_ms: number;
  version?: string;
  room_active: boolean;
  hosting: boolean;
  gpu?: string;
  resolution?: string;
  has_preview?: boolean;
}

export interface FriendInvitePayload {
  id: string;
  from_device_id: string;
  from_name: string;
  from_ip?: string;
  invite_string: string;
  preset: PermissionPreset;
}

export interface FriendKnockPayload {
  id: string;
  from_device_id: string;
  from_name: string;
  from_ip: string;
}

export interface JoinRequest {
  pending_id: string;
  room_code: string;
  client_id: string;
  client_name: string;
  preset: PermissionPreset;
}

export interface CheckItem {
  id: string;
  title: string;
  status: 'ok' | 'warn' | 'error';
  detail: string;
  can_auto_fix: boolean;
  needs_admin: boolean;
  fix_label?: string;
}

export interface DoctorReport {
  checks: CheckItem[];
  ok_count: number;
  total_count: number;
  message?: string;
}

export interface FileOffer {
  id: string;
  name: string;
  size: number;
  sha256: string;
  sender_name: string;
  stream_url?: string;
}

export interface TransferProgress {
  id: string;
  name: string;
  direction: 'send' | 'recv';
  bytes: number;
  total: number;
  percent: number;
  status: 'active' | 'done' | 'error';
  saved_path?: string;
  error?: string;
}

export interface AppSnapshot {
  server: ServerStatus;
  local_server: LocalServerStatus;
  hosting: boolean;
  host_engine: string;
  host_error?: string;
  my_hosts: HostInfo[];
  room: RoomState;
  client: ClientSessionState;
  echo_cancel: EchoCancelStatus;
  runtime: RuntimeStatus;
  settings: SettingsDTO;
  self_gpu?: string;
  self_resolution?: string;
  all_displays?: DisplayInfo[];
  selected_display_ids?: string[];
  active_display_streams?: DisplayStreamSpec[];
  guest_can_switch_display: boolean;
  remote_displays?: DisplayInfo[];
  remote_active_display_ids?: string[];
  remote_guest_can_switch: boolean;
  client_cursor_mode?: 'off' | 'virtual' | 'real';
  client_cursor_color?: string;
}
