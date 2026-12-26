import { Call, Events, Window } from '@wailsio/runtime';
import type {
  AppSnapshot,
  ChangelogResponse,
  ChatMessage,
  DisplayInfo,
  DoctorReport,
  FileOffer,
  Friend,
  FriendLiveStatus,
  GuestPermissions,
  PermissionPreset,
  RuntimeStatus,
  SettingsDTO,
  SetupProgressEvent,
  UpdateInfo,
} from './types';

const SERVICE = 'github.com/local/warplink/internal/app.WarpLinkService';

function isInsideWails(): boolean {
  return typeof window !== 'undefined' && (window.location.hostname === 'wails.localhost' || Boolean((window as unknown as { _wails?: unknown })._wails));
}

export function hasWailsRuntime(): boolean {
  return isInsideWails();
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  return (await Call.ByName(`${SERVICE}.${method}`, ...args)) as T;
}

export const WindowControls = {
  minimize: () => {
    try {
      Window.Minimise();
    } catch {
      /* preview mode */
    }
  },
  toggleMaximize: () => {
    try {
      Window.ToggleMaximise();
    } catch {
      /* preview mode */
    }
  },
  close: () => {
    try {
      Window.Close();
    } catch {
      /* preview mode */
    }
  },
};

export const AppAPI = {
  getSnapshot: () => call<AppSnapshot>('GetSnapshot'),
  reconnectServer: () => call<void>('ReconnectServer'),
  testServerPing: (url: string) => call<number>('TestServerPing', url),

  // Host controls
  startLocalServer: () => call<string>('StartLocalServer'),
  stopLocalServer: () => call<void>('StopLocalServer'),
  startHosting: () => call<void>('StartHosting'),
  stopHosting: () => call<void>('StopHosting'),
  createRoom: (preset: PermissionPreset, appName: string) =>
    call<string>('CreateRoom', preset, appName),
  closeRoom: () => call<void>('CloseRoom'),
  setRoomPreset: (preset: PermissionPreset) => call<void>('SetRoomPreset', preset),
  updateGuestPermissions: (sessionId: number, perms: GuestPermissions) =>
    call<void>('UpdateGuestPermissions', sessionId, perms),
  setEchoCancelDiscord: (enabled: boolean) => call<void>('SetEchoCancelDiscord', enabled),
  kickGuest: (sessionId: number) => call<void>('KickGuest', sessionId),

  // Client controls
  connectPersonalHost: (deviceId: string) => call<void>('ConnectPersonalHost', deviceId),
  joinRoom: (roomCode: string) => call<void>('JoinRoom', roomCode),
  disconnectClient: () => call<void>('DisconnectClient'),

  // Setup & runtime
  refreshRuntime: () => call<RuntimeStatus>('RefreshRuntime'),
  installMoonlight: () => call<string>('InstallMoonlight'),
  installSunshinePortable: () => call<string>('InstallSunshinePortable'),
  installApollo: () => call<string>('InstallApollo'),

  // Settings
  getSettings: () => call<SettingsDTO>('GetSettings'),
  saveSettings: (s: SettingsDTO) => call<SettingsDTO>('SaveSettings', s),
  regenerateOwnerToken: () => call<string>('RegenerateOwnerToken'),

  // Self-updater & changelog
  checkUpdate: () => call<UpdateInfo>('CheckUpdate'),
  applyUpdate: () => call<void>('ApplyUpdate'),
  getChangelog: () => call<ChangelogResponse>('GetChangelog'),

  // Built-in real-time chat
  getChatMessages: () => call<ChatMessage[]>('GetChatMessages'),
  sendChatMessage: (text: string) => call<ChatMessage>('SendChatMessage', text),
  clearChat: () => call<void>('ClearChat'),

  // Friends & Approval
  listFriends: () => call<FriendLiveStatus[]>('ListFriends'),
  refreshFriends: () => call<FriendLiveStatus[]>('RefreshFriends'),
  addOrUpdateFriend: (f: Partial<Friend>) => call<Friend>('AddOrUpdateFriend', f),
  deleteFriend: (id: string) => call<void>('DeleteFriend', id),
  inviteFriend: (id: string) => call<void>('InviteFriend', id),
  knockFriend: (id: string) => call<void>('KnockFriend', id),
  acceptFriendInvite: (inviteString: string) => call<void>('AcceptFriendInvite', inviteString),
  acceptFriendKnock: (knockId: string, preset: PermissionPreset) =>
    call<void>('AcceptFriendKnock', knockId, preset),
  respondJoinRequest: (
    pendingId: string,
    approved: boolean,
    preset: PermissionPreset,
    trustFriend: boolean
  ) => call<void>('RespondJoinRequest', pendingId, approved, preset, trustFriend),

  // Doctor diagnostics
  runDoctor: () => call<DoctorReport>('RunDoctor'),
  fixDoctorItem: (id: string) => call<DoctorReport>('FixDoctorItem', id),
  fixAllDoctor: () => call<DoctorReport>('FixAllDoctor'),

  // P2P Clipboard & File transfer
  sendClipboard: () => call<void>('SendClipboard'),
  setAutoClipboard: (enabled: boolean) => call<void>('SetAutoClipboard', enabled),
  offerFile: (filePath: string) => call<FileOffer>('OfferFile', filePath),
  acceptFileOffer: (offerId: string) => call<string>('AcceptFileOffer', offerId),
  rejectFileOffer: (offerId: string) => call<void>('RejectFileOffer', offerId),

  // Display / SudoVDA & Overlay HUD
  listDisplays: () => call<DisplayInfo[]>('ListDisplays'),
  setHostDisplay: (outputName: string) => call<void>('SetHostDisplay', outputName),
  setSelectedHostDisplays: (displayIds: string[]) => call<void>('SetSelectedHostDisplays', displayIds),
  setGuestCanSwitchDisplay: (allow: boolean) => call<void>('SetGuestCanSwitchDisplay', allow),
  switchActiveDisplay: (displayId: string) => call<void>('SwitchActiveDisplay', displayId),
  requestHostDisplaySwitch: (displayId: string) => call<void>('RequestHostDisplaySwitch', displayId),
  requestHostMultiDisplay: (displayIds: string[]) => call<void>('RequestHostMultiDisplay', displayIds),
  setVirtualDisplayMode: (enabled: boolean, resetPersistence: boolean) =>
    call<void>('SetVirtualDisplayMode', enabled, resetPersistence),
  setOverlayVisible: (visible: boolean) => call<void>('SetOverlayVisible', visible),
  setOverlayInteractive: (interactive: boolean) => call<void>('SetOverlayInteractive', interactive),

  // Live 16:9 screen previews
  getSelfPreview: () => call<string>('GetSelfPreview'),
  getFriendPreview: (friendId: string) => call<string>('GetFriendPreview', friendId),
};

export function onEvent<T>(event: string, cb: (data: T) => void): () => void {
  try {
    return Events.On(event, (ev) => {
      const raw = ev?.data;
      // Wails v3 may wrap a single payload inside a 1-element array, or pass the object directly.
      // Never unwrap multi-element arrays (which are real list payloads).
      const payload = Array.isArray(raw) && raw.length === 1 ? raw[0] : raw;
      cb(payload as T);
    });
  } catch {
    return () => {};
  }
}

export function onSetupProgress(cb: (ev: SetupProgressEvent) => void): () => void {
  return onEvent<SetupProgressEvent>('setup:progress', cb);
}
